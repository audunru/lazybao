package ui

import (
	"reflect"
	"runtime/debug"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// crash records the first panic of a program. The panic value is dropped, because it can hold a
// secret; only the stack is kept. Command goroutines and the event loop share it.
type crash struct {
	mu    sync.Mutex
	stack []byte
	done  chan struct{} // closed at the first panic
}

func (c *crash) record() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stack == nil {
		c.stack = debug.Stack()
		close(c.done)
	}
}

func (c *crash) get() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stack
}

// crashMsg tells the event loop that a panic happened, so that Update returns tea.Quit.
type crashMsg struct{}

type safeModel struct {
	inner tea.Model
	crash *crash
}

// Safe wraps m so that a panic in its Init, Update or View, or in a tea.Cmd that they return
// (also inside tea.Batch and tea.Sequence), is recovered. The program then quits through
// tea.Quit, so Bubble Tea restores the terminal. Use Crashed and CrashStack on the final model.
//
// The callback of a tea.Exec command is not covered: Bubble Tea calls it on its own, after the
// external process ends. Such a callback must recover its own panics.
func Safe(m tea.Model) tea.Model {
	return safeModel{inner: m, crash: &crash{done: make(chan struct{})}}
}

// Crashed reports whether a model from Safe recovered a panic.
func Crashed(final tea.Model) bool {
	return CrashStack(final) != nil
}

// CrashStack returns the stack of the recovered panic, or nil. It does not hold the panic value.
func CrashStack(final tea.Model) []byte {
	s, ok := final.(safeModel)
	if !ok {
		return nil
	}
	return s.crash.get()
}

func (s safeModel) Init() (cmd tea.Cmd) {
	defer func() {
		if recover() != nil {
			s.crash.record()
			cmd = tea.Quit
		}
	}()
	// A panic in View has no tea.Cmd to return; this command turns it into a crashMsg.
	watch := func() tea.Msg {
		<-s.crash.done
		return crashMsg{}
	}
	return tea.Batch(watch, s.wrap(s.inner.Init()))
}

func (s safeModel) Update(msg tea.Msg) (m tea.Model, cmd tea.Cmd) {
	if _, ok := msg.(crashMsg); ok || s.crash.get() != nil {
		return s, tea.Quit
	}
	defer func() {
		if recover() != nil {
			s.crash.record()
			m, cmd = s, tea.Quit
		}
	}()
	inner, innerCmd := s.inner.Update(msg)
	s.inner = inner
	return s, s.wrap(innerCmd)
}

// View always uses the alternate screen, so that no frame stays in the scrollback after the
// program exits or crashes: a frame can hold a secret.
func (s safeModel) View() (v tea.View) {
	defer func() { v.AltScreen = true }()
	if s.crash.get() != nil {
		return tea.NewView("")
	}
	defer func() {
		if recover() != nil {
			s.crash.record()
			v = tea.NewView("")
		}
	}()
	return s.inner.View()
}

var cmdType = reflect.TypeFor[tea.Cmd]()

// wrap returns a command that runs cmd and recovers a panic in it. When cmd returns a list of
// commands (tea.BatchMsg, or the unexported message of tea.Sequence), each one is wrapped too, so
// that no command that Bubble Tea runs later is left without a recover.
func (s safeModel) wrap(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() (msg tea.Msg) {
		defer func() {
			if recover() != nil {
				s.crash.record()
				msg = crashMsg{}
			}
		}()
		msg = cmd()
		v := reflect.ValueOf(msg)
		if v.Kind() != reflect.Slice || v.Type().Elem() != cmdType {
			return msg
		}
		cmds := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			c, _ := v.Index(i).Interface().(tea.Cmd)
			cmds.Index(i).Set(reflect.ValueOf(s.wrap(c)))
		}
		return cmds.Interface()
	}
}
