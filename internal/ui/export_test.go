package ui

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// FakeClock is a clock for the tests. Its time moves only with Advance.
type FakeClock struct {
	mu      sync.Mutex
	elapsed time.Duration
	waits   []fakeWait
}

// fakeWait is a command that waits: done is closed when the fake time passes deadline.
type fakeWait struct {
	deadline time.Duration
	done     chan struct{}
}

// NewFakeClock returns a fake clock at time 0.
func NewFakeClock() *FakeClock { return &FakeClock{} }

func (c *FakeClock) after(d time.Duration, msg tea.Msg) tea.Cmd {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := fakeWait{deadline: c.elapsed + d, done: make(chan struct{})}
	c.waits = append(c.waits, w)
	return func() tea.Msg {
		<-w.done
		return msg
	}
}

func (c *FakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Unix(0, 0).Add(c.elapsed)
}

// Jump moves the fake time by d and releases no wait, as a machine that sleeps: the wall clock
// moves, and the timers do not.
func (c *FakeClock) Jump(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.elapsed += d
	for i := range c.waits {
		c.waits[i].deadline += d
	}
}

// Waits returns the number of commands that wait.
func (c *FakeClock) Waits() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.waits)
}

// Advance moves the fake time by d and releases every wait whose deadline is now passed. It does
// not block.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.elapsed += d
	waits := c.waits[:0]
	for _, w := range c.waits {
		if w.deadline <= c.elapsed {
			close(w.done)
			continue
		}
		waits = append(waits, w)
	}
	c.waits = waits
}

// NewWithClock is New with the fake clock clk.
func NewWithClock(c bao.Client, opts Options, clk *FakeClock) tea.Model {
	return newModel(c, opts, clk)
}
