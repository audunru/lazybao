//go:build integration

package ui_test

import (
	"maps"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

func TestAddTwoKeysOneVersion(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, data, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			addKey(t, tm, f, "added-a", seed.EditValues()[0])
			addKey(t, tm, f, "added-b", seed.EditValues()[1])
			f.waitFor(t, "2 staged")
			tm.Send(keyS)
			f.waitFor(t, "Save version 2?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 2")
			finish(t, tm, keyQ)
			// Version 2 has the keys of version 1 as they were, and the two added keys.
			want := maps.Clone(data)
			want["added-a"], want["added-b"] = seed.EditValues()[0], seed.EditValues()[1]
			checkSaved(t, path, 2, want)
		})
	}
}

// openNewPath starts the UI with token, makes a new path that does not exist yet and adds the key
// k with value. It returns the path inside the mount.
func openNewPath(t *testing.T, token, value string) (string, *teatest.TestModel, *frames) {
	t.Helper()
	path := integration.EditPath(t)
	tm, f := startReal(t, token, ui.Options{})
	f.waitFor(t, "secret/")
	newPath(tm, "secret/"+path)
	tm.Send(enter)
	f.waitFor(t, "new secret · edit · 0 staged")
	addKey(t, tm, f, "kk", value)
	f.waitFor(t, "1 staged")
	return path, tm, f
}

func TestNewPathReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, tm, f := openNewPath(t, token, seed.EditValues()[0])
			tm.Send(keyS)
			f.waitFor(t, "Save version 1?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 1")
			finish(t, tm, keyQ)
			checkSaved(t, path, 1, map[string]any{"kk": seed.EditValues()[0]})
		})
	}
}

func TestNewPathConflictReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, tm, f := openNewPath(t, token, seed.EditValues()[1])
			// Somebody else makes the secret after the user started the new path.
			other := map[string]any{"other": "x"}
			if v := integration.Put(t, path, other); v != 1 {
				t.Fatalf("Put gave version %d; want 1", v)
			}
			tm.Send(keyS)
			f.waitFor(t, "Save version 1?")
			tm.Send(keyY)
			f.waitFor(t, "a secret was made at this path after you started")
			f.waitFor(t, "1 staged")
			quitWithChanges(t, tm)
			// The write with cas 0 was refused: the secret is still the version of the other write.
			checkSaved(t, path, 1, other)
		})
	}
}
