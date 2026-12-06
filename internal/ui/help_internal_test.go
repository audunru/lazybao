package ui

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
)

// testKeys is 79 cells of items and 7 separators: 100 cells on one line.
var testKeys = []key.Binding{
	key.NewBinding(key.WithKeys("j"), key.WithHelp("j/k", "move")),
	key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter/l/→", "open")),
	key.NewBinding(key.WithKeys("h"), key.WithHelp("h/←", "close")),
	key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
	key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "go to path")),
	key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter")),
	key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "less")),
	key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
}

const testKeysLine = "j/k move · enter/l/→ open · h/← close · / filter · g go to path · esc clear filter · " +
	"? less · q quit"

func TestHelpViewShortCut(t *testing.T) {
	if got := helpView(newHelp(), testKeys, 100, 1); got != testKeysLine {
		t.Errorf("width 100: %q; want %q", got, testKeysLine)
	}
	// 58 and 59 leave 1 or 2 cells after the last item that fits: help.Model gives no "…" there.
	for _, w := range []int{99, 60, 59, 58, 41, 40} {
		got := helpView(newHelp(), testKeys, w, 1)
		if strings.Contains(got, "\n") || lipgloss.Width(got) > w || !strings.HasSuffix(got, " …") {
			t.Errorf("width %d: %q; want one line of at most %d cells that ends in \" …\"", w, got, w)
		}
	}
}

func TestHelpViewFullWraps(t *testing.T) {
	got := helpView(newHelp(), testKeys, 40, 10)
	lines := strings.Split(got, "\n")
	if len(lines) < 2 {
		t.Fatalf("one line: %q", got)
	}
	for _, l := range lines {
		if lipgloss.Width(l) > 40 || strings.Contains(l, "…") {
			t.Errorf("line %q is wider than 40 or has \"…\"", l)
		}
	}
	if joined := strings.Join(lines, " · "); joined != testKeysLine {
		t.Errorf("the lines give %q; want %q", joined, testKeysLine)
	}
}

func TestHelpViewMaxLines(t *testing.T) {
	lines := strings.Split(helpView(newHelp(), testKeys, 40, 2), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[1], " …") || lipgloss.Width(lines[1]) > 40 {
		t.Errorf("lines = %q; want 2 lines, the last ends in \" …\"", lines)
	}
}

func TestHelpViewTiny(t *testing.T) {
	for _, w := range []int{0, 1, 5} {
		for _, n := range []int{1, 3} {
			for _, l := range strings.Split(helpView(newHelp(), testKeys, w, n), "\n") {
				if lipgloss.Width(l) > max(w, 1) {
					t.Errorf("width %d, %d lines: line %q is too wide", w, n, l)
				}
			}
		}
	}
}

func TestHelpViewSkipsDisabled(t *testing.T) {
	off := key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "hidden"), key.WithDisabled())
	if got := helpView(newHelp(), append([]key.Binding{off}, testKeys...), 100, 1); got != testKeysLine {
		t.Errorf("got %q; want %q", got, testKeysLine)
	}
}
