package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// clock makes the commands that wait. The tests use a fake clock, so that they do not wait.
type clock interface {
	// after gives a command that waits d and then sends msg.
	after(d time.Duration, msg tea.Msg) tea.Cmd
}

// realClock waits with tea.Tick.
type realClock struct{}

func (realClock) after(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// idleMsg hides the shown values when the user did not press a key for HideAfter. gen is the
// login, seq the read and n the idle number of the secret; an idleMsg with an old number does
// nothing.
type idleMsg struct{ gen, seq, n int }

// defaultHideAfter is the idle time when Options.HideAfter is 0.
const defaultHideAfter = 30 * time.Second
