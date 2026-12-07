package ui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// openAddName opens db, starts edit mode and opens the name editor of a new key.
func openAddName(t *testing.T) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(keyN)
	f.waitFor(t, "add a key: name")
	f.waitFor(t, "enter ok")
	return c, tm, f
}

// addKey adds the key name with value from the key list in edit mode.
func addKey(t *testing.T, tm *teatest.TestModel, f *frames, name, value string) {
	t.Helper()
	tm.Send(keyN)
	f.waitFor(t, "add a key: name")
	typeText(tm, name)
	tm.Send(enter)
	f.waitFor(t, "add "+name)
	typeText(tm, value)
	tm.Send(enter)
	f.waitGone(t, "add "+name)
}

func TestAddKeyEmptyName(t *testing.T) {
	_, tm, f := openAddName(t)
	tm.Send(enter)
	f.waitFor(t, "the key name is empty")
	// Typing clears the message.
	typeText(tm, "x")
	f.waitGone(t, "the key name is empty")
	tm.Send(keyEsc)
	f.waitFor(t, "· edit · 0 staged")
	finish(t, tm, keyQ)
}

func TestAddKeyDuplicateName(t *testing.T) {
	_, tm, f := openAddName(t)
	typeText(tm, "password")
	tm.Send(enter)
	f.waitFor(t, "key password exists")
	tm.Send(keyEsc)
	f.waitFor(t, "· edit · 0 staged")
	// A key that edit mode added is refused too.
	addKey(t, tm, f, "VAL-K", "VAL-ADDED")
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyN)
	typeText(tm, "VAL-K")
	tm.Send(enter)
	f.waitFor(t, "key VAL-K exists")
	tm.Send(keyEsc)
	f.waitFor(t, "· edit · 1 staged")
	quitWithChanges(t, tm)
}

func TestAddKeyStagesAndSaves(t *testing.T) {
	c, tm, f := openAddName(t)
	tm.Send(keyEsc)
	addKey(t, tm, f, "api", "VAL-API")
	// An empty value is a value too.
	addKey(t, tm, f, "empty", "")
	f.waitFor(t, "· edit · 2 staged")
	f.waitFor(t, "> + empty")
	f.waitFor(t, "  + api")
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	f.waitFor(t, "added    api")
	f.waitFor(t, "added    empty")
	tm.Send(keyY)
	f.waitFor(t, "saved version 2")
	f.waitFor(t, "> empty")
	finish(t, tm, keyQ)
	writes := c.writeCalls()
	if len(writes) != 1 {
		t.Fatalf("%d writes; want 1", len(writes))
	}
	w := writes[0]
	if w.CAS != 1 || len(w.Data) != 4 {
		t.Errorf("write with cas %d and %d keys; want cas 1 and 4 keys", w.CAS, len(w.Data))
	}
	if w.Data["api"] != "VAL-API" || w.Data["empty"] != "" {
		t.Error("the write does not have the added values")
	}
	if w.Data["password"] != dbSecret.Data["password"] || w.Data["username"] != dbSecret.Data["username"] {
		t.Error("the write changed a key that the user did not edit")
	}
}

func TestAddKeyEscInValueStagesNothing(t *testing.T) {
	_, tm, f := openAddName(t)
	typeText(tm, "api")
	tm.Send(enter)
	f.waitFor(t, "add api")
	typeText(tm, "VAL-API")
	tm.Send(keyEsc)
	f.waitGone(t, "add api")
	f.waitFor(t, "· edit · 0 staged")
	if strings.Contains(f.current(), "api") {
		t.Error("the key list shows the cancelled key")
	}
	finish(t, tm, keyQ)
}

func TestAddKeyDiscardRemovesIt(t *testing.T) {
	_, tm, f := openAddName(t)
	tm.Send(keyEsc)
	addKey(t, tm, f, "api", "VAL-API")
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyEsc)
	f.waitFor(t, askDiscardText)
	tm.Send(keyY)
	f.waitFor(t, "e edit")
	if strings.Contains(f.current(), "api") {
		t.Error("the key list shows the discarded key")
	}
	finish(t, tm, keyQ)
}

func TestAddKeyNameTakesQPasteAndHelp(t *testing.T) {
	_, tm, f := openAddName(t)
	tm.Send(keyQ)
	tm.Send(tea.PasteMsg{Content: "?-pasted"})
	f.waitFor(t, "q?-pasted")
	// ctrl+e does not open a text area for a name.
	tm.Send(keyCtrlE)
	tm.Send(enter)
	f.waitFor(t, "add q?-pasted")
	tm.Send(keyCtrlE)
	f.waitFor(t, "ctrl+d stage")
	tm.Send(keyCtrlD)
	f.waitFor(t, "· edit · 1 staged")
	quitWithChanges(t, tm)
}

// A new key whose value editor is open is a change, also with an empty value: ctrl+c asks.
func TestAddKeyValueEditorAsksQuit(t *testing.T) {
	_, tm, f := openAddName(t)
	typeText(tm, "api")
	tm.Send(enter)
	f.waitFor(t, "add api")
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	finish(t, tm, ctrlC)
}
