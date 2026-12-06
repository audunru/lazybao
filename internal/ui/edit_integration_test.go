//go:build integration

package ui_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

// editTokens are the tokens that the edit tests run with. The narrow token can write under app/*.
var editTokens = map[string]string{"root": seed.RootToken, "narrow": seed.NarrowToken}

// openEditCopy puts a copy of the types seed data at a new path, opens it with token and returns
// the path and the data of version 1.
func openEditCopy(t *testing.T, token string) (string, map[string]any, *teatest.TestModel, *frames) {
	t.Helper()
	data := maps.Clone(seedVersion1(t, seed.Prefix+"/app/types"))
	path := integration.EditPath(t)
	if v := integration.Put(t, path, data); v != 1 {
		t.Fatalf("Put gave version %d; want 1", v)
	}
	tm, f := startReal(t, token, ui.Options{})
	f.waitFor(t, "secret/")
	openSeedSecret(tm, path)
	f.waitFor(t, "version 1")
	return path, data, tm, f
}

// The keys of the types secret in the list are sorted: array, boolean, multiline, null, number,
// object, string. moveDown moves the cursor down n rows.
func moveDown(tm *teatest.TestModel, n int) {
	for range n {
		tm.Send(keyJ)
	}
}

const (
	rowsToMultiline = 2
	rowsToString    = 4 // from multiline
)

// sameJSON reports whether a and b have the same JSON text. Get gives numbers as json.Number, and
// the seed data has float64.
func sameJSON(a, b any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && reflect.DeepEqual(x, y)
}

// checkSaved checks that path has version, that the keys in changed differ from data, and that all
// other keys are as in data. The messages name keys, never values.
func checkSaved(t *testing.T, path string, version int, data map[string]any, changed ...string) {
	t.Helper()
	v, got := integration.Get(t, path)
	if v != version {
		t.Errorf("version %d; want %d", v, version)
	}
	if len(got) != len(data) {
		t.Errorf("%d keys; want %d", len(got), len(data))
	}
	isChanged := map[string]bool{}
	for _, k := range changed {
		isChanged[k] = true
	}
	for k, want := range data {
		same := sameJSON(got[k], want)
		if isChanged[k] && same {
			t.Errorf("key %s is not changed", k)
		}
		if !isChanged[k] && !same {
			t.Errorf("key %s changed", k)
		}
	}
}

func TestEditOneValue(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, data, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			moveDown(tm, rowsToMultiline+rowsToString)
			tm.Send(enter)
			f.waitFor(t, "edit string")
			tm.Send(keyCtrlU)
			typeText(tm, seed.EditValues()[0])
			tm.Send(enter)
			f.waitFor(t, "1 staged")
			tm.Send(keyS)
			f.waitFor(t, "Save version 2?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 2")
			finish(t, tm, keyQ)
			checkSaved(t, path, 2, data, "string")
		})
	}
}

func TestEditTwoValuesOneVersion(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, data, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			moveDown(tm, rowsToMultiline)
			tm.Send(enter)
			f.waitFor(t, "edit multiline")
			// The text area has the old lines. The new text goes in front of them.
			typeText(tm, seed.EditValues()[2])
			tm.Send(keyCtrlD)
			f.waitFor(t, "1 staged")
			moveDown(tm, rowsToString)
			tm.Send(enter)
			f.waitFor(t, "edit string")
			tm.Send(keyCtrlU)
			typeText(tm, seed.EditValues()[1])
			tm.Send(enter)
			f.waitFor(t, "2 staged")
			tm.Send(keyS)
			f.waitFor(t, "Save version 2?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 2")
			finish(t, tm, keyQ)
			checkSaved(t, path, 2, data, "string", "multiline")
		})
	}
}

func TestEditConflictReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, data, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			moveDown(tm, rowsToMultiline+rowsToString)
			tm.Send(enter)
			f.waitFor(t, "edit string")
			tm.Send(keyCtrlU)
			typeText(tm, seed.EditValues()[3])
			tm.Send(enter)
			f.waitFor(t, "1 staged")
			// Somebody else writes version 2 after the user read version 1.
			if v := integration.Put(t, path, data); v != 2 {
				t.Fatalf("Put gave version %d; want 2", v)
			}
			tm.Send(keyS)
			f.waitFor(t, "Save version 2?")
			tm.Send(keyY)
			f.waitFor(t, "changed after you read version 1")
			f.waitFor(t, "1 staged")
			quitWithChanges(t, tm)
			// The write was refused: the secret is still version 2 with the data of the root write.
			checkSaved(t, path, 2, data)
		})
	}
}
