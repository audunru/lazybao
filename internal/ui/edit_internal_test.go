package ui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
// was read.
func TestEditUnchangedKeepsValue(t *testing.T) {
	v := viewOf(map[string]any{"k": "a\nb c", "n": json.Number("3.50")}).startEdit()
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

// TestEditRefusesControlCharacters checks that a string with a control character other than "\n"
// opens no editor: the editor would change it.
func TestEditRefusesControlCharacters(t *testing.T) {
	for _, val := range []string{"a\r\nb", "a\tb", "a\rb", "a\x1bb", "a\uFFFDb"} {
		v := viewOf(map[string]any{"k": val}).startEdit()
		v = send(t, v, press("enter"))
		if v.editorOpen() {
			t.Errorf("value %q: the editor opened", val)
		}
		if want := "cannot edit k: the editor would change characters in it"; v.note != want {
			t.Errorf("value %q: note %q; want %q", val, v.note, want)
		}
		if keys := v.stagedKeys(); len(keys) != 0 {
			t.Errorf("value %q: staged keys %q; want none", val, keys)
		}
	}
	v := viewOf(map[string]any{"k": "a\nb"}).startEdit()
	v = send(t, v, press("enter"))
	if !v.editorOpen() || !v.ed.multi {
		t.Error("a value with a new line did not open a text area")
	}
	v = viewOf(map[string]any{"k": []any{"a\tb"}}).startEdit()
	v = send(t, v, press("enter"))
	if !v.editorOpen() {
		t.Error("a list with a tab in a string did not open the editor")
	}
}

// TestEditLongValueAddsLine checks that the text area has no line limit below the value.
func TestEditLongValueAddsLine(t *testing.T) {
	lines := make([]string, 120)
	for i := range lines {
		lines[i] = "line"
	}
	v := viewOf(map[string]any{"k": strings.Join(lines, "\n")}).startEdit()
	v = send(t, v, press("enter")).sized(60, 20)
	if !v.editorOpen() || !v.ed.multi {
		t.Fatal("the 120-line value did not open a text area")
	}
	v = send(t, v, press("enter"))
	if n := v.ed.area.LineCount(); n != 121 {
		t.Errorf("%d lines after enter; want 121", n)
	}
	for _, l := range v.editorLines(60) {
		if w := lipgloss.Width(l); w > 60 {
			t.Errorf("an editor line is %d cells; want at most 60", w)
		}
	}
}

// TestSaveReadOnly checks that save writes nothing with --read-only.
func TestSaveReadOnly(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"}).startEdit()
	v.staged["k"] = "new"
	b, cmd := browse{readOnly: true, sec: v}.save()
	if cmd != nil || b.sec.saving || b.saves != 0 {
		t.Error("save started a write with --read-only")
	}
}

// TestReloginClearsQuestion checks that a new login closes an open question.
func TestReloginClearsQuestion(t *testing.T) {
	b := browse{tree: newTree([]string{"secret"}), focus: keysFocus, sec: viewOf(map[string]any{"k": "v"})}
	b.sec.ask = askQuit
	if b, _ = b.relogin(2); b.sec.ask != askNone {
		t.Error("relogin kept the open question")
	}
}

// readStub is a bao.Client whose Read gives s. Other methods are not used.
type readStub struct {
	bao.Client
	s bao.Secret
}

func (r readStub) Read(context.Context, string, string) (bao.Secret, error) { return r.s, nil }

// savingBrowse is browse in key focus with a save that runs.
func savingBrowse(read bao.Secret) browse {
	b := browse{
		client: readStub{s: read}, ctx: context.Background(), tree: newTree([]string{"secret"}),
		focus: keysFocus, sec: viewOf(map[string]any{"k": "old"}).startEdit(), saves: 1,
		written: map[string]bool{},
	}
	b.sec.staged = map[string]any{"k": "new"}
	b.sec.saving = true
	return b
}

// TestReloginWaitsForSave checks that a new login during a save sends the check read only after
// the save ends, so that the check read sees the result of the save.
func TestReloginWaitsForSave(t *testing.T) {
	b, cmd := savingBrowse(bao.Secret{Version: 2, Data: map[string]any{"k": "new"}}).relogin(2)
	if cmd != nil {
		t.Fatal("relogin sent the check read while the save runs")
	}
	b, cmd = b.update(writeMsg{save: 1, version: 2})
	if cmd == nil {
		t.Fatal("no check read after the save")
	}
	msg, ok := cmd().(readMsg)
	if !ok || !msg.check {
		t.Fatalf("the command after the save gives %T; want a check readMsg", msg)
	}
	b, _ = b.update(msg)
	if b.sec.s.Version != 2 || b.sec.editing {
		t.Errorf("version %d, editing %v after the check read; want 2, false", b.sec.s.Version, b.sec.editing)
	}
}

// TestOldTokenDeniedSave checks that a save of the old token that gets Denied after a new login
// does not say that the new token cannot write, and does not check the new token again.
func TestOldTokenDeniedSave(t *testing.T) {
	b, _ := savingBrowse(bao.Secret{Version: 1, Data: map[string]any{"k": "old"}}).relogin(2)
	b, cmd := b.update(writeMsg{save: 1, err: &bao.Error{Kind: bao.Denied, Status: 403}})
	if b.sec.saveErr != oldTokenSaveText {
		t.Errorf("save text %q; want %q", b.sec.saveErr, oldTokenSaveText)
	}
	if cmd == nil {
		t.Fatal("no check read after the save")
	}
	if _, ok := cmd().(readMsg); !ok {
		t.Error("the command after the save is not the check read")
	}
}

// TestEditRefusesReplacementInJSON checks that a value that is not a string, with U+FFFD in its
// JSON text, opens no editor: the editor would drop the character.
func TestEditRefusesReplacementInJSON(t *testing.T) {
	v := viewOf(map[string]any{"k": map[string]any{"name": "a�b", "port": json.Number("1")}}).startEdit()
	v = send(t, v, press("enter"))
	if v.editorOpen() {
		t.Error("the editor opened for a JSON value with U+FFFD")
	}
	if want := "cannot edit k: the editor would change characters in it"; v.note != want {
		t.Errorf("note %q; want %q", v.note, want)
	}
}

// TestCheck404KeepsChanges checks that a check read that finds no secret keeps the staged changes:
// somebody deleted the secret, the token is not the problem.
func TestCheck404KeepsChanges(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"}).startEdit()
	v.staged = map[string]any{"k": "new"}
	v = v.checked(bao.Secret{}, &bao.Error{Kind: bao.Other, Status: 404})
	if !v.editing || len(v.stagedKeys()) != 1 || v.errText != "" {
		t.Fatal("a 404 check read dropped the staged changes")
	}
	if want := "no secret at this path now; a save will be refused"; v.note != want {
		t.Errorf("note %q; want %q", v.note, want)
	}
}

// TestCheckNewPath checks the check read of a new path: a 404 is as expected, and a secret at the
// path gives a note. The staged changes stay in both cases.
func TestCheckNewPath(t *testing.T) {
	newView := func() secretView {
		v := secretView{mount: "secret", path: "app/new", isNew: true}.startEdit()
		v.staged["k"] = "v"
		return v
	}
	v := newView().checked(bao.Secret{}, &bao.Error{Kind: bao.Other, Status: 404})
	if !v.editing || !v.isNew || len(v.stagedKeys()) != 1 || v.note != "" {
		t.Errorf("a 404 check read of a new path gave note %q, editing %v", v.note, v.editing)
	}
	v = newView().checked(bao.Secret{Version: 1, Data: map[string]any{"other": "x"}}, nil)
	if want := "a secret exists at this path now; a save will be refused"; v.note != want {
		t.Errorf("note %q; want %q", v.note, want)
	}
	if !v.editing || len(v.stagedKeys()) != 1 {
		t.Error("the check read dropped the staged changes")
	}
}

// TestCheckWithoutEditLoads checks that a check read loads the secret when no edit is open, so that
// a later edit starts from the latest version.
func TestCheckWithoutEditLoads(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"})
	v = v.checked(bao.Secret{Version: 6, Data: map[string]any{"k": "newer"}}, nil)
	if v.s.Version != 6 || v.s.Data["k"] != "newer" {
		t.Errorf("version %d after the check read; want 6 with the new data", v.s.Version)
	}
}

// TestReloginKeepsConflict checks that relogin clears only the error of a Denied save: a conflict
// has nothing to do with the old token.
func TestReloginKeepsConflict(t *testing.T) {
	b := browse{tree: newTree([]string{"secret"}), focus: keysFocus, sec: viewOf(map[string]any{"k": "v"})}
	b.sec.saveErr = saveError(&bao.Error{Kind: bao.Conflict, Status: 400}, 1)
	if b, _ = b.relogin(2); b.sec.saveErr == "" {
		t.Error("relogin cleared the conflict text")
	}
	b.sec.saveErr = saveError(&bao.Error{Kind: bao.Denied, Status: 403}, 1)
	if b, _ = b.relogin(3); b.sec.saveErr != "" {
		t.Error("relogin kept the permission-denied text of the old token")
	}
}

// TestCheckAfterSaveKeepsNote checks that the check read after a save keeps the note of the save,
// and that a check read with a network error keeps the saved view.
func TestCheckAfterSaveKeepsNote(t *testing.T) {
	v := viewOf(map[string]any{"k": "old"}).startEdit()
	v.staged = map[string]any{"k": "new"}
	v.saving = true
	v = v.saved(2, nil)
	n := v.checked(bao.Secret{Version: 2, Data: map[string]any{"k": "new"}}, nil)
	if n.note != "saved version 2" {
		t.Errorf("note %q after the check read; want the note of the save", n.note)
	}
	n = v.checked(bao.Secret{}, &bao.Error{Kind: bao.Unreachable})
	if n.errText != "" || n.s.Version != 2 || n.note != "saved version 2" {
		t.Errorf("a check read with a network error changed the saved view (version %d)", n.s.Version)
	}
}

// TestCheckKeepsHistory checks that the check read after a save keeps a version history that the
// user opened before it came back, and that a failed check read drops it with the view.
func TestCheckKeepsHistory(t *testing.T) {
	v := viewOf(map[string]any{"k": "v"})
	v.hist = &history{list: bao.History{Current: 1}}
	if n := v.checked(bao.Secret{Version: 2, Data: map[string]any{"k": "new"}}, nil); n.hist == nil || n.s.Version != 2 {
		t.Error("the check read closed the history, or did not read version 2")
	}
	if n := v.checked(bao.Secret{}, &bao.Error{Kind: bao.Denied, Status: 403}); n.hist != nil {
		t.Error("a Denied check read kept the history")
	}
}

// TestCheckDuringSaveWaits checks that a check read that comes while a save runs does not drop the
// save: it runs again after the save.
func TestCheckDuringSaveWaits(t *testing.T) {
	b := savingBrowse(bao.Secret{Version: 2, Data: map[string]any{"k": "new"}})
	b, _ = b.update(readMsg{seq: b.seq, check: true, err: &bao.Error{Kind: bao.Denied, Status: 403}})
	if !b.sec.saving || !b.sec.editing || b.sec.errText != "" {
		t.Fatal("a check read during a save dropped the save")
	}
	b, cmd := b.update(writeMsg{save: 1, version: 2})
	if b.sec.s.Version != 2 {
		t.Errorf("version %d after the save; want 2", b.sec.s.Version)
	}
	if cmd == nil {
		t.Fatal("no check read after the save")
	}
	if msg, ok := cmd().(readMsg); !ok || !msg.check {
		t.Error("the command after the save is not the check read")
	}
}

// TestNewTokenDeniedSave checks that a save with the token of the current login that gets Denied
// says that this token cannot write and checks the token. A check read that waits runs only after
// the token check found the token alive: a dead token must keep the changes for the next login.
func TestNewTokenDeniedSave(t *testing.T) {
	b := savingBrowse(bao.Secret{Version: 1, Data: map[string]any{"k": "old"}})
	b, _ = b.update(readMsg{seq: b.seq, check: true})
	b, cmd := b.update(writeMsg{save: 1, err: &bao.Error{Kind: bao.Denied, Status: 403}})
	if b.sec.saveErr != deniedSaveText {
		t.Errorf("save text %q; want %q", b.sec.saveErr, deniedSaveText)
	}
	if cmd == nil {
		t.Fatal("no token check after the Denied save")
	}
	if _, ok := cmd().(recheckMsg); !ok {
		t.Fatal("the command after the Denied save is not the token check alone")
	}
	b, cmd = b.tokenChecked()
	if cmd == nil {
		t.Fatal("no check read after the token check")
	}
	if msg, ok := cmd().(readMsg); !ok || !msg.check {
		t.Error("the command after the token check is not the check read")
	}
	if _, cmd = b.tokenChecked(); cmd != nil {
		t.Error("a second token check sent the check read again")
	}
}
