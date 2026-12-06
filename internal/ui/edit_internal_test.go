package ui

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

func ctrl(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }

// send gives each message to the view in turn.
func send(t *testing.T, v secretView, msgs ...tea.Msg) secretView {
	t.Helper()
	for _, msg := range msgs {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			v, _ = v.key(msg)
		case tea.PasteMsg:
			v, _ = v.editorInput(msg)
		}
	}
	return v
}

func TestParseJSONValue(t *testing.T) {
	for _, s := range []string{"4", `"s"`, "null", "[1]", "{}", " 4\n"} {
		if _, err := parseJSONValue(s); err != nil {
			t.Errorf("parseJSONValue(%q) gave an error", s)
		}
	}
	for _, s := range []string{"{", "1 2", "", "  "} {
		if _, err := parseJSONValue(s); err == nil {
			t.Errorf("parseJSONValue(%q) gave no error", s)
		}
	}
	if v, _ := parseJSONValue("4"); v != json.Number("4") {
		t.Errorf("parseJSONValue(4) is %T; want json.Number", v)
	}
}

func TestEditJSONStagesNumber(t *testing.T) {
	v := viewOf(map[string]any{"n": json.Number("3")}).startEdit()
	v = send(t, v, press("enter"), ctrl('u'), press("4"), ctrl('d'))
	if v.editorOpen() {
		t.Fatal("ctrl+d did not close the editor")
	}
	if got := v.staged["n"]; got != json.Number("4") {
		t.Error("staged n is not the number 4")
	}
}

func TestEditToAreaStagesNewline(t *testing.T) {
	v := viewOf(map[string]any{"k": "ab"}).startEdit()
	v = send(t, v, press("enter"), ctrl('e'), press("enter"), press("c"), ctrl('d'))
	if got := v.staged["k"]; got != "ab\nc" {
		t.Error("staged k is not the text with the new line")
	}
}

// TestEditPasteEscapeStaged checks what a pasted escape sequence stages. The bubbles editors
// remove control characters from all input, so they never reach the staged value or the screen.
func TestEditPasteEscapeStaged(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"}).startEdit()
	v = send(t, v, press("enter"), ctrl('u'), tea.PasteMsg{Content: "evil\x1b[2J\x1b]52;c;ZZ\x07"}, press("enter"))
	if got, want := v.staged["k"], "evil[2J]52;c;ZZ"; got != want {
		t.Error("staged k is not the pasted text without control characters")
	}
}

// TestEditUnchangedKeepsValue checks that an editor closed without a change keeps the value that
// was read, also when the editor cleaned its text.
func TestEditUnchangedKeepsValue(t *testing.T) {
	v := viewOf(map[string]any{"k": "a\r\nb\tc", "n": json.Number("3.50")}).startEdit()
	v = send(t, v, press("enter"), ctrl('d'), press("j"), press("enter"), ctrl('d'))
	if keys := v.stagedKeys(); len(keys) != 0 {
		t.Errorf("staged keys %q; want none", keys)
	}
}

// TestEditStageKeepsCopies checks that a stage does not change the staged map of an earlier copy
// of the view.
func TestEditStageKeepsCopies(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"}).startEdit()
	before := v
	v = send(t, v, press("enter"), ctrl('u'), press("x"), press("enter"))
	if v.staged["k"] != "x" {
		t.Fatal("staged k is not the typed text")
	}
	if before.staged["k"] != "old" {
		t.Error("the stage changed the staged map of an earlier copy")
	}
}

func TestEditHasChangesWhileTyping(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"}).startEdit()
	v = send(t, v, press("enter"))
	if v.hasChanges() {
		t.Error("hasChanges is true for an editor without a change")
	}
	v = send(t, v, press("x"))
	if !v.hasChanges() {
		t.Error("hasChanges is false for an editor with a change")
	}
}

func TestLateSaveCheckOnLoginIgnored(t *testing.T) {
	m := model{state: login}
	got, cmd := m.Update(lookupMsg{info: bao.TokenInfo{NoExpiry: true}, recheck: true, save: true})
	if got.(model).state != login || cmd != nil {
		t.Error("a late token check of a save left the login screen")
	}
}
