package ui_test

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
)

var keyShiftJ = tea.KeyPressMsg{Code: 'j', Mod: tea.ModShift, Text: "J"}

// openJSON opens db, starts edit mode and opens the JSON editor.
func openJSON(t *testing.T) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "J json")
	tm.Send(keyShiftJ)
	f.waitFor(t, "edit as JSON")
	f.waitFor(t, "ctrl+d stage")
	return c, tm, f
}

// clearArea erases the text of the JSON editor of db: the cursor is at the end of the text.
func clearArea(tm *teatest.TestModel) {
	for range 100 {
		tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
}

// errorLine gives the line of frame that has the message s, without the frame around it.
func errorLine(frame, s string) string {
	for l := range strings.SplitSeq(frame, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	return ""
}

func TestJSONInvalidCannotBeSaved(t *testing.T) {
	c, tm, f := openJSON(t)
	f.waitFor(t, "VAL-USER-1")
	// Text after the object, on the line of the "}".
	typeText(tm, "VAL-X")
	tm.Send(keyCtrlD)
	const msg = "not valid JSON at line 4, column 2"
	f.waitFor(t, msg)
	if !strings.Contains(f.current(), "edit as JSON") {
		t.Fatal("the JSON editor closed after invalid JSON")
	}
	// The error line has no part of the text.
	if l := errorLine(f.current(), msg); strings.Contains(l, "VAL") {
		t.Error("the error line has a part of the text")
	}
	// s is typed in the text area: no save question.
	tm.Send(keyS)
	f.waitGone(t, msg)
	tm.Send(keyCtrlD)
	f.waitFor(t, "not valid JSON at line 4, column 2")
	if f.anyContains("Save version") {
		t.Error("a save question showed for invalid JSON")
	}
	tm.Send(keyEsc)
	f.waitGone(t, "edit as JSON")
	f.waitFor(t, "· edit · 0 staged")
	finish(t, tm, keyQ)
	if n := len(c.writeCalls()); n != 0 {
		t.Errorf("%d writes; want 0", n)
	}
}

func TestJSONNotAnObject(t *testing.T) {
	_, tm, f := openJSON(t)
	clearArea(tm)
	f.waitGone(t, "VAL-USER-1")
	typeText(tm, "[]")
	tm.Send(keyCtrlD)
	f.waitFor(t, "the JSON is not an object")
	quitWithChanges(t, tm)
}

func TestJSONEditStagesAndSaves(t *testing.T) {
	c, tm, f := openJSON(t)
	clearArea(tm)
	f.waitGone(t, "VAL-USER-1")
	tm.Send(tea.PasteMsg{Content: "{\n\"username\": \"VAL-USER-NEW\",\n\"api\": \"VAL-API\"\n}"})
	f.waitFor(t, "VAL-API")
	tm.Send(keyCtrlD)
	f.waitGone(t, "edit as JSON")
	f.waitFor(t, "· edit · 3 staged")
	f.waitFor(t, "+ api")
	f.waitFor(t, "- password")
	f.waitFor(t, "~ username")
	from := f.count()
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	f.waitFor(t, "added    api")
	f.waitFor(t, "deleted  password")
	f.waitFor(t, "changed  username")
	tm.Send(keyY)
	f.waitFor(t, "saved version 2")
	finish(t, tm, keyQ)
	if f.anySince(from, "VAL-") {
		t.Error("a frame after the JSON editor shows a value")
	}
	writes := c.writeCalls()
	if len(writes) != 1 {
		t.Fatalf("%d writes; want 1", len(writes))
	}
	want := map[string]any{"username": "VAL-USER-NEW", "api": "VAL-API"}
	if w := writes[0]; w.CAS != 1 || !reflect.DeepEqual(w.Data, want) {
		t.Errorf("the write has cas %d and keys that are not the JSON object", w.CAS)
	}
}

func TestJSONUnchangedStagesNothing(t *testing.T) {
	_, tm, f := openJSON(t)
	tm.Send(keyCtrlD)
	f.waitGone(t, "edit as JSON")
	f.waitFor(t, "· edit · 0 staged")
	finish(t, tm, keyQ)
}

func TestJSONChangedTextAsksOnQuit(t *testing.T) {
	_, tm, f := openJSON(t)
	typeText(tm, " ")
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	finish(t, tm, ctrlC)
}
