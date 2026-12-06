package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// clock makes the commands that wait. The tests use a fake clock, so that they do not wait.
type clock interface {
	// after gives a command that waits d and then sends msg.
	after(d time.Duration, msg tea.Msg) tea.Cmd
	// now is the time now.
	now() time.Time
}

// realClock waits with tea.Tick.
type realClock struct{}

func (realClock) after(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

func (realClock) now() time.Time { return time.Now() }

// idleMsg is the end of a wait of the idle timer. gen is the login and seq the read; an idleMsg of
// an earlier login or read does nothing.
type idleMsg struct{ gen, seq int }

// defaultHideAfter is the idle time when Options.HideAfter is 0.
const defaultHideAfter = 30 * time.Second
