package ui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

var (
	keyQuestion = tea.KeyPressMsg{Code: '?', Text: "?"}
	keyY        = tea.KeyPressMsg{Code: 'y', Text: "y"}
)

// manyClient is a logged-in fake with mount secret, which holds the secrets item1 to itemN.
func manyClient(n int) *fakeClient {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item%d", i+1)
	}
	return browseClient([]string{"secret"}, listing(map[string][]string{"": items}))
}

func TestHelpToggle(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(keyQuestion)
	f.waitFor(t, "esc clear filter")
	f.waitFor(t, "? less")
	tm.Send(keyQuestion)
	f.waitFor(t, "? more")
	f.waitGone(t, "esc clear filter")
	done()
}

func TestHelpToggleNarrow(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.WindowSizeMsg{Width: 40, Height: 10})
	tm.Send(keyQuestion)
	descs := []string{"move", "open", "close", "filter", "go to path", "clear filter", "less", "quit"}
	f.waitUntil(t, "with the full help in 10 lines of 40 cells", func(frame string) bool {
		for _, d := range descs {
			if !strings.Contains(frame, d) {
				return false
			}
		}
		// The status line is checked in TestStatusLineNarrow.
		_, below, _ := strings.Cut(frame, "\n")
		return strings.Count(frame, "\n")+1 == 10 && maxLineWidth(below) <= 40
	})
	done()
}

func TestQuestionMarkTypedInInputs(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	tm.Send(keyQuestion)
	f.waitFor(t, "/?")
	if strings.Contains(f.current(), "? less") {
		t.Error("? in the filter opened the full help")
	}
	tm.Send(keyEsc)
	tm.Send(keyG)
	tm.Send(keyQuestion)
	f.waitFor(t, "go to: secret/?") // the filter "?" matched nothing and moved the cursor to secret/
	if strings.Contains(f.current(), "? less") {
		t.Error("? in the go-to field opened the full help")
	}
	tm.Send(keyEsc)
	done()
}

func TestHelpToggleKeepsCursorVisible(t *testing.T) {
	tm, f := start(t, manyClient(40))
	f.waitFor(t, "secret/") // see TestStatusLineNarrow
	tm.Send(tea.WindowSizeMsg{Width: 60, Height: 15})
	tm.Send(enter)
	f.waitFor(t, "item1")
	for range 45 {
		tm.Send(keyJ)
	}
	tm.Send(keyQuestion)
	f.waitFor(t, "? less")
	if !strings.Contains(f.current(), "│> ") {
		t.Errorf("the cursor row is not visible:\n%s", f.current())
	}
	finish(t, tm, keyQ)
}

func TestHelpToggleInKeyFocus(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyA)
	f.waitFor(t, "VAL-USER-1")
	tm.Send(keyY)
	f.waitFor(t, "to the clipboard")
	// ? is the next key after the copy, so the note goes, and the full help shows.
	tm.Send(keyQuestion)
	f.waitFor(t, "? less")
	f.waitFor(t, "h/←/esc back")
	if !strings.Contains(f.current(), "VAL-USER-1") {
		t.Error("? hid the shown values")
	}
	finish(t, tm, keyQ)
}
