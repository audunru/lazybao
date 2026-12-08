//go:build integration

package ui_test

import (
	"strconv"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

// openRealHistory opens path with token and presses v. want is the current version.
func openRealHistory(t *testing.T, token, path string, want int) (*teatest.TestModel, *frames) {
	t.Helper()
	tm, f := startReal(t, token, ui.Options{})
	f.waitFor(t, "secret/")
	openSeedSecret(tm, path)
	f.waitFor(t, "version "+strconv.Itoa(want))
	tm.Send(keyV)
	f.waitFor(t, "> version "+strconv.Itoa(want))
	return tm, f
}

// fourVersions writes 4 versions of {"k": EditValues()[i]} to a new path, then deletes version 2
// and destroys version 3. It returns the path.
func fourVersions(t *testing.T) string {
	t.Helper()
	path := integration.EditPath(t)
	for _, v := range seed.EditValues() {
		integration.Put(t, path, map[string]any{"k": v})
	}
	integration.DeleteVersion(t, path, 2)
	integration.DestroyVersion(t, path, 3)
	return path
}

func TestHistoryListReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			tm, f := openRealHistory(t, token, fourVersions(t), 4)
			for _, s := range []string{"> version 4  current", "  version 3  destroyed", "  version 2  deleted", "  version 1"} {
				f.waitFor(t, s)
			}
			finish(t, tm, keyQ)
			noEditValue(t, f)
		})
	}
}

func TestHistoryViewReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			tm, f := openRealHistory(t, token, fourVersions(t), 4)
			down(tm, 3)
			f.waitFor(t, "> version 1")
			tm.Send(enter)
			f.waitFor(t, "the current version is 4")
			f.waitFor(t, masked)
			noEditValue(t, f)
			tm.Send(enter)
			f.waitFor(t, seed.EditValues()[0])
			tm.Send(keyH)
			tm.Send(keyK)
			f.waitFor(t, "> version 2")
			tm.Send(enter)
			f.waitFor(t, "version 2 is deleted")
			finish(t, tm, keyQ)
		})
	}
}

// noEditValue fails when a frame shows one of the edit values. The message names no value.
func noEditValue(t *testing.T, f *frames) {
	t.Helper()
	for i, v := range seed.EditValues() {
		if f.anyContains(v) {
			t.Errorf("a frame shows edit value %d before the user showed it", i)
		}
	}
}

func TestHistoryDiffReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			ev := seed.EditValues()
			path := integration.EditPath(t)
			integration.Put(t, path, map[string]any{"a": ev[0], "b": ev[1]})
			integration.Put(t, path, map[string]any{"a": ev[2], "c": ev[3]})
			tm, f := openRealHistory(t, token, path, 2)
			tm.Send(keyJ)
			f.waitFor(t, "> version 1")
			tm.Send(keyD)
			f.waitFor(t, "version 1 → version 2 · 3 changed")
			for _, row := range []string{"> ~ a", "  - b", "  + c"} {
				f.waitFor(t, row)
			}
			noEditValue(t, f)
			tm.Send(enter)
			f.waitFor(t, "version 1: "+ev[0])
			f.waitFor(t, "version 2: "+ev[2])
			if f.anyContains(ev[1]) || f.anyContains(ev[3]) {
				t.Error("the diff shows a value of a key that was not shown")
			}
			finish(t, tm, keyQ)
		})
	}
}
