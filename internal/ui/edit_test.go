package ui_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

var keyE = tea.KeyPressMsg{Code: 'e', Text: "e"}

const readOnlyNote = "read-only: lazybao was started with --read-only"

func TestEditModeHead(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	f.waitFor(t, "e edit")
	tm.Send(keyE)
	f.waitFor(t, "version 1 · edit · 0 staged")
	f.waitFor(t, "enter edit")
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestEditReadOnly(t *testing.T) {
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": dbSecret}), func(c *fakeClient) tea.Model {
		return ui.New(c, ui.Options{Mounts: []string{"secret"}, ReadOnly: true})
	})
	f.waitFor(t, "password")
	f.waitFor(t, "y copy")
	if strings.Contains(lastLine(f.current()), "e edit") {
		t.Error("the help line shows e edit with --read-only")
	}
	tm.Send(keyE)
	f.waitFor(t, readOnlyNote)
	finish(t, tm, keyQ)
	if f.anyContains("· edit") {
		t.Error("edit mode started with --read-only")
	}
}

func TestEditDeletedSecret(t *testing.T) {
	for name, s := range map[string]bao.Secret{
		"deleted":   {Version: 2, Deleted: true},
		"destroyed": {Version: 2, Deleted: true, Destroyed: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": s}))
			f.waitFor(t, "version 2 is "+name)
			tm.Send(keyE)
			f.waitUntil(t, "with the note in the help line", func(frame string) bool {
				return lastLine(frame) == "version 2 is "+name
			})
			finish(t, tm, keyQ)
			if f.anyContains("· edit") {
				t.Error("edit mode started on a " + name + " version")
			}
		})
	}
}

func TestEditNoKeys(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1}}))
	f.waitFor(t, "no keys")
	tm.Send(keyE)
	f.waitFor(t, "no keys to edit")
	finish(t, tm, keyQ)
	if f.anyContains("· edit") {
		t.Error("edit mode started on a secret without keys")
	}
}

func TestEditEscWithoutChangesLeaves(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(keyEsc)
	f.waitGone(t, "· edit")
	f.waitFor(t, "version 1")
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
}

func TestEditValuesMasked(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	f.waitCount(t, masked, 2)
	finish(t, tm, keyQ)
	noValue(t, f)
}

var (
	keyCtrlD = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	keyCtrlE = tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}
)

// openEdit opens db, starts edit mode and opens the editor of password.
func openEdit(t *testing.T) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(enter)
	f.waitFor(t, "edit password")
	return c, tm, f
}

// openTypesEdit opens types with s (version 1), starts edit mode and opens the editor of k, the
// first key.
func openTypesEdit(t *testing.T, s bao.Secret, k string) (*teatest.TestModel, *frames) {
	t.Helper()
	tm, f := openTypes(t, s)
	f.waitFor(t, "version 1")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(enter)
	f.waitFor(t, "edit "+k)
	return tm, f
}

func TestEditStageString(t *testing.T) {
	c, tm, f := openEdit(t)
	f.waitFor(t, "VAL-PASS-2")
	f.waitFor(t, "enter stage")
	tm.Send(keyCtrlU)
	typeText(tm, "new-1")
	f.waitFor(t, "new-1")
	tm.Send(enter)
	f.waitFor(t, "> ~ password")
	f.waitFor(t, "version 1 · edit · 1 staged")
	f.waitCount(t, masked, 2)
	if strings.Contains(f.current(), "~ username") {
		t.Error("username has the staged marker")
	}
	quitWithChanges(t, tm)
	if n := len(c.writeCalls()); n != 0 {
		t.Errorf("%d writes; want 0", n)
	}
}

func TestEditCancel(t *testing.T) {
	_, tm, f := openEdit(t)
	typeText(tm, "x")
	tm.Send(keyEsc)
	f.waitGone(t, "edit password")
	f.waitFor(t, "· edit · 0 staged")
	f.waitCount(t, masked, 2)
	finish(t, tm, keyQ)
}

func TestEditBackToOldValueClearsMarker(t *testing.T) {
	_, tm, f := openEdit(t)
	tm.Send(keyCtrlU)
	typeText(tm, "new-1")
	tm.Send(enter)
	f.waitFor(t, "1 staged")
	tm.Send(enter)
	f.waitFor(t, "edit password")
	tm.Send(keyCtrlU)
	typeText(tm, "VAL-PASS-2")
	tm.Send(enter)
	f.waitFor(t, "· edit · 0 staged")
	if strings.Contains(f.current(), "~ password") {
		t.Error("password has the staged marker after an edit back to the value that was read")
	}
	finish(t, tm, keyQ)
}

func TestEditJSONValue(t *testing.T) {
	tm, f := openTypesEdit(t, bao.Secret{Version: 1, Data: map[string]any{"n": json.Number("3")}}, "n")
	f.waitFor(t, "ctrl+d stage")
	typeText(tm, "{")
	tm.Send(keyCtrlD)
	f.waitFor(t, "not valid JSON")
	if !strings.Contains(f.current(), "edit n") {
		t.Fatal("the editor closed after a value that is not valid JSON")
	}
	tm.Send(keyCtrlU)
	typeText(tm, "4")
	f.waitGone(t, "not valid JSON")
	tm.Send(keyCtrlD)
	f.waitGone(t, "edit n")
	f.waitFor(t, "> ~ n")
	f.waitFor(t, "1 staged")
	quitWithChanges(t, tm)
}

func TestEditMultiLine(t *testing.T) {
	tm, f := openTypesEdit(t, bao.Secret{Version: 1, Data: map[string]any{"m": "VAL-A\nVAL-B"}}, "m")
	f.waitFor(t, "ctrl+d stage")
	f.waitFor(t, "VAL-B")
	tm.Send(enter)
	typeText(tm, "VAL-C")
	f.waitFor(t, "VAL-C")
	if !strings.Contains(f.current(), "edit m") {
		t.Fatal("enter closed the text area")
	}
	tm.Send(keyCtrlD)
	f.waitGone(t, "edit m")
	f.waitFor(t, "1 staged")
	quitWithChanges(t, tm)
}

func TestEditToArea(t *testing.T) {
	_, tm, f := openEdit(t)
	f.waitFor(t, "enter stage")
	tm.Send(keyCtrlE)
	f.waitFor(t, "ctrl+d stage")
	f.waitFor(t, "VAL-PASS-2")
	tm.Send(enter)
	typeText(tm, "c")
	tm.Send(keyCtrlD)
	f.waitGone(t, "edit password")
	f.waitFor(t, "1 staged")
	quitWithChanges(t, tm)
}

func TestEditPaste(t *testing.T) {
	_, tm, f := openEdit(t)
	tm.Send(keyCtrlU)
	tm.Send(tea.PasteMsg{Content: "pasted-1"})
	f.waitFor(t, "pasted-1")
	tm.Send(enter)
	f.waitFor(t, "1 staged")
	quitWithChanges(t, tm)
}

func TestEditPasteEscape(t *testing.T) {
	_, tm, f := openEdit(t)
	tm.Send(keyCtrlU)
	tm.Send(tea.PasteMsg{Content: "evil\x1b[2J\x1b]52;c;ZZ\x07"})
	f.waitFor(t, "evil")
	tm.Send(enter)
	f.waitFor(t, "1 staged")
	tm.Send(keyA)
	f.waitFor(t, "username  VAL-USER-1")
	quitWithChanges(t, tm)
	if f.anyContains("\x1b[2J") || f.anyContains("\x1b]52") {
		t.Error("a frame holds the escape sequence of the pasted text")
	}
}

func TestEditAreaCRLFAndTab(t *testing.T) {
	tm, f := openTypesEdit(t, bao.Secret{Version: 1, Data: map[string]any{"k": "a\r\nb\tc"}}, "k")
	f.waitFor(t, "ctrl+d stage")
	if w := maxLineWidth(f.current()); w > 80 {
		t.Errorf("a line of the frame is %d cells; want at most 80", w)
	}
	tm.Send(keyCtrlD)
	f.waitGone(t, "edit k")
	f.waitFor(t, "· edit · 0 staged")
	finish(t, tm, keyQ)
}

func TestEditResize(t *testing.T) {
	tm, f := openTypesEdit(t, bao.Secret{Version: 1, Data: map[string]any{"m": "VAL-A\nVAL-B"}}, "m")
	f.waitFor(t, "ctrl+d stage")
	tm.Send(tea.WindowSizeMsg{Width: 50, Height: 15})
	f.waitUntil(t, "is at most 50 cells wide", func(frame string) bool {
		return maxLineWidth(frame) <= 50 && strings.Contains(frame, "edit m")
	})
	finish(t, tm, ctrlC)
}

func TestEditNoIdleHideInEditor(t *testing.T) {
	clk, tm, f := openIdle(t, 30*time.Second)
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(keyA)
	f.waitFor(t, "VAL-USER-1")
	tm.Send(enter)
	f.waitFor(t, "edit password")
	clk.Advance(time.Minute)
	stillShown(t, f, "in the editor")
	if !strings.Contains(f.current(), "edit password") {
		t.Fatal("the editor closed after the idle time")
	}
	tm.Send(keyEsc)
	f.waitGone(t, "edit password")
	// The idle timer did not hide the key list under the editor.
	f.waitFor(t, "VAL-USER-1")
	clk.Advance(time.Minute)
	f.waitCount(t, masked, 2)
	finish(t, tm, keyQ)
}

func TestEditQTypedInEditor(t *testing.T) {
	_, tm, f := openEdit(t)
	tm.Send(keyCtrlU)
	tm.Send(keyQ)
	typeText(tm, "?-typed")
	f.waitFor(t, "q?-typed")
	if strings.Contains(f.current(), "j/k") {
		t.Error("? opened the full help in the editor")
	}
	quitWithChanges(t, tm)
}

const (
	askDiscardText = "Discard the staged changes? y/N"
	askQuitText    = "Quit and discard the staged changes? y/N"
)

var keyN = tea.KeyPressMsg{Code: 'n', Text: "n"}

// quitWithChanges quits with changes: ctrl+c asks the quit question, and a second ctrl+c quits.
func quitWithChanges(t *testing.T, tm *teatest.TestModel) {
	t.Helper()
	tm.Send(ctrlC)
	finish(t, tm, ctrlC)
}

// stageOne opens db, starts edit mode and stages a new password.
func stageOne(t *testing.T) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c, tm, f := openEdit(t)
	tm.Send(keyCtrlU)
	typeText(tm, "new-1")
	tm.Send(enter)
	f.waitFor(t, "· edit · 1 staged")
	return c, tm, f
}

func TestEscWithChangesAsks(t *testing.T) {
	c, tm, f := stageOne(t)
	tm.Send(keyEsc)
	f.waitFor(t, askDiscardText)
	f.waitFor(t, "y yes · any other key: no")
	tm.Send(keyN)
	f.waitGone(t, askDiscardText)
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyEsc)
	f.waitFor(t, askDiscardText)
	tm.Send(keyY)
	f.waitGone(t, "· edit")
	f.waitFor(t, "version 1")
	finish(t, tm, keyQ)
	if reads := c.readCalls(); len(reads) != 2 || reads[1] != "secret/app/db" {
		t.Errorf("reads %q; want a second read of secret/app/db", reads)
	}
}

func TestLeaveWithChangesAsks(t *testing.T) {
	_, tm, f := stageOne(t)
	tm.Send(keyH)
	f.waitFor(t, askDiscardText)
	tm.Send(enter)
	f.waitGone(t, askDiscardText)
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyH)
	f.waitFor(t, askDiscardText)
	tm.Send(keyY)
	f.waitFor(t, ">       db")
	finish(t, tm, keyQ)
}

func TestQuitWithChangesAsks(t *testing.T) {
	_, tm, f := stageOne(t)
	tm.Send(keyQ)
	f.waitFor(t, askQuitText)
	tm.Send(keyN)
	f.waitGone(t, askQuitText)
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyQ)
	f.waitFor(t, askQuitText)
	finish(t, tm, keyY)
}

func TestCtrlCWithChangesAsks(t *testing.T) {
	_, tm, f := stageOne(t)
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	finish(t, tm, ctrlC)
}

func TestUnstagedEditorTextAsks(t *testing.T) {
	_, tm, f := openEdit(t)
	typeText(tm, "x")
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	finish(t, tm, ctrlC)
}

func TestQuitWithoutChanges(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	finish(t, tm, keyQ)
	if f.anyContains(askQuitText) {
		t.Error("q without changes asked the quit question")
	}
}

func TestQuitQuestionAfterCopy(t *testing.T) {
	_, tm, f := stageOne(t)
	tm.Send(keyY)
	f.waitFor(t, "to the clipboard")
	tm.Send(keyQ)
	f.waitFor(t, "y yes · any other key: no")
	finish(t, tm, keyY)
}
