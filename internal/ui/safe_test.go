package ui_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/ui"
)

const secret = "SECRET-VALUE-123"

// where tells panicky where to panic after the first key press.
type where int

const (
	nowhere where = iota
	inInit
	inUpdate
	inView
	inCmd
	inBatchCmd
	inSequenceCmd
)

type panicky struct {
	where   where
	pressed bool
}

func boom() tea.Msg { panic(secret) }

func noop() tea.Msg { return nil }

func (m panicky) Init() tea.Cmd {
	if m.where == inInit {
		panic(secret)
	}
	return nil
}

func (m panicky) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	if key.String() == "q" {
		return m, tea.Quit
	}
	m.pressed = true
	switch m.where {
	case inUpdate:
		panic(secret)
	case inCmd:
		return m, boom
	case inBatchCmd:
		return m, tea.Batch(noop, tea.Sequence(noop, boom))
	case inSequenceCmd:
		return m, tea.Sequence(noop, tea.Batch(noop, boom))
	}
	return m, nil
}

func (m panicky) View() tea.View {
	if m.pressed && m.where == inView {
		panic(secret)
	}
	return tea.NewView("panicky\n")
}

// runSafe runs Safe(m) with Bubble Tea's own panic catching off, as run does, so that a panic
// that Safe misses crashes the test binary.
func runSafe(t *testing.T, m tea.Model, keys ...string) tea.Model {
	t.Helper()
	tm := teatest.NewTestModel(t, ui.Safe(m),
		teatest.WithInitialTermSize(80, 24),
		teatest.WithProgramOptions(tea.WithoutCatchPanics()))
	for _, k := range keys {
		tm.Send(tea.KeyPressMsg{Code: rune(k[0]), Text: k})
	}
	final := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second))
	out, err := io.ReadAll(tm.FinalOutput(t))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte(secret)) {
		t.Errorf("final output contains %q", secret)
	}
	if bytes.Contains(ui.CrashStack(final), []byte(secret)) {
		t.Errorf("crash stack contains %q", secret)
	}
	return final
}

func assertCrashed(t *testing.T, m panicky) {
	t.Helper()
	final := runSafe(t, m, "x")
	if !ui.Crashed(final) {
		t.Fatal("Crashed(final) = false, want true")
	}
	if len(ui.CrashStack(final)) == 0 {
		t.Error("CrashStack(final) is empty")
	}
}

func TestPanicInInit(t *testing.T) { assertCrashed(t, panicky{where: inInit}) }

func TestPanicInUpdate(t *testing.T) { assertCrashed(t, panicky{where: inUpdate}) }

func TestPanicInView(t *testing.T) { assertCrashed(t, panicky{where: inView}) }

func TestPanicInCmd(t *testing.T) { assertCrashed(t, panicky{where: inCmd}) }

func TestPanicInBatchCmd(t *testing.T) { assertCrashed(t, panicky{where: inBatchCmd}) }

func TestPanicInSequenceCmd(t *testing.T) { assertCrashed(t, panicky{where: inSequenceCmd}) }

func TestNoPanic(t *testing.T) {
	final := runSafe(t, panicky{}, "x", "q")
	if ui.Crashed(final) {
		t.Fatal("Crashed(final) = true, want false")
	}
	if ui.CrashStack(final) != nil {
		t.Error("CrashStack(final) is not nil")
	}
}

func TestNotSafe(t *testing.T) {
	if ui.Crashed(ui.New(&fakeClient{addr: addr}, ui.Options{})) || ui.CrashStack(ui.New(&fakeClient{addr: addr}, ui.Options{})) != nil {
		t.Error("a model that Safe did not wrap reports a crash")
	}
}

func TestViewUsesAltScreen(t *testing.T) {
	if !ui.Safe(ui.New(&fakeClient{addr: addr}, ui.Options{})).View().AltScreen {
		t.Error("View().AltScreen = false, want true")
	}
}

func TestViewUsesAltScreenAfterCrash(t *testing.T) {
	m := ui.Safe(panicky{where: inView, pressed: true})
	if !m.View().AltScreen {
		t.Error("View().AltScreen = false at the panic, want true")
	}
	if !ui.Crashed(m) {
		t.Fatal("Crashed(m) = false, want true")
	}
	if !m.View().AltScreen {
		t.Error("View().AltScreen = false after the crash, want true")
	}
}
