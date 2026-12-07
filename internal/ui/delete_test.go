package ui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
)

var keyD = tea.KeyPressMsg{Code: 'd', Text: "d"}

const askEmptyText = "Version 2 will have no keys. Save it? y/N"

// openDelete opens db, starts edit mode and deletes password, the key at the cursor.
func openDelete(t *testing.T) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit · 0 staged")
	tm.Send(keyD)
	f.waitFor(t, "· edit · 1 staged")
	f.waitFor(t, "> - password")
	return c, tm, f
}

func TestDeleteKeyStagesAndSaves(t *testing.T) {
	c, tm, f := openDelete(t)
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	f.waitFor(t, "deleted  password")
	tm.Send(keyY)
	f.waitFor(t, "saved version 2")
	finish(t, tm, keyQ)
	writes := c.writeCalls()
	if len(writes) != 1 {
		t.Fatalf("%d writes; want 1", len(writes))
	}
	w := writes[0]
	if w.CAS != 1 || len(w.Data) != 1 {
		t.Errorf("write with cas %d and %d keys; want cas 1 and 1 key", w.CAS, len(w.Data))
	}
	if _, ok := w.Data["password"]; ok {
		t.Error("the write has the deleted key")
	}
	if w.Data["username"] != dbSecret.Data["username"] {
		t.Error("the write changed a key that the user did not edit")
	}
}

func TestDeleteKeyUndo(t *testing.T) {
	c, tm, f := openDelete(t)
	tm.Send(keyD)
	f.waitFor(t, "· edit · 0 staged")
	f.waitGone(t, "- password")
	tm.Send(keyS)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == "nothing to save"
	})
	finish(t, tm, keyQ)
	if n := len(c.writeCalls()); n != 0 {
		t.Errorf("%d writes; want 0", n)
	}
}

// An undo gives back the value that was read, not a staged change from before the delete.
func TestDeleteKeyUndoDropsChange(t *testing.T) {
	_, tm, f := stageOne(t)
	f.waitFor(t, "~ password")
	tm.Send(keyD)
	f.waitFor(t, "> - password")
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyD)
	f.waitFor(t, "· edit · 0 staged")
	finish(t, tm, keyQ)
}

func TestDeleteAddedKeyRemovesIt(t *testing.T) {
	_, tm, f := openAddName(t)
	tm.Send(keyEsc)
	addKey(t, tm, f, "api", "VAL-API")
	f.waitFor(t, "> + api")
	tm.Send(keyD)
	f.waitFor(t, "· edit · 0 staged")
	if strings.Contains(f.current(), "api") {
		t.Error("the key list shows the deleted added key")
	}
	finish(t, tm, keyQ)
}

func TestDeleteKeyEscAsks(t *testing.T) {
	_, tm, f := openDelete(t)
	tm.Send(keyEsc)
	f.waitFor(t, askDiscardText)
	tm.Send(keyY)
	f.waitFor(t, "e edit")
	f.waitGone(t, "- password")
	finish(t, tm, keyQ)
}

func TestDeleteKeyEnterGivesNote(t *testing.T) {
	_, tm, f := openDelete(t)
	tm.Send(enter)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == "password is deleted; d to undo"
	})
	if strings.Contains(f.current(), "edit password") {
		t.Error("enter opened the editor of a deleted key")
	}
	quitWithChanges(t, tm)
}

// A null value is read as nil, as a missing key is. Its delete is a change too.
func TestDeleteNullKey(t *testing.T) {
	tm, f := openTypes(t, bao.Secret{Version: 1, Data: map[string]any{"a": nil, "b": "VAL-B"}})
	f.waitFor(t, "version 1")
	tm.Send(keyE)
	f.waitFor(t, "· edit · 0 staged")
	tm.Send(keyD)
	f.waitFor(t, "> - a")
	f.waitFor(t, "· edit · 1 staged")
	quitWithChanges(t, tm)
}

func TestDeleteAllKeysAsksTwice(t *testing.T) {
	c, tm, f := openDelete(t)
	tm.Send(keyJ)
	tm.Send(keyD)
	f.waitFor(t, "· edit · 2 staged")
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, askEmptyText)
	tm.Send(keyN)
	f.waitGone(t, askEmptyText)
	f.waitFor(t, "· edit · 2 staged")
	if n := len(c.writeCalls()); n != 0 {
		t.Errorf("%d writes after no; want 0", n)
	}
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, askEmptyText)
	tm.Send(keyY)
	f.waitFor(t, "saved version 2")
	f.waitFor(t, "no keys")
	finish(t, tm, keyQ)
	writes := c.writeCalls()
	if len(writes) != 1 {
		t.Fatalf("%d writes; want 1", len(writes))
	}
	if w := writes[0]; w.CAS != 1 || len(w.Data) != 0 {
		t.Errorf("write with cas %d and %d keys; want cas 1 and 0 keys", w.CAS, len(w.Data))
	}
}
