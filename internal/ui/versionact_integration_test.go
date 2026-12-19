//go:build integration

package ui_test

import (
	"testing"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

// threeVersions writes 3 versions of {"k": EditValues()[i]} to a new path and returns it.
func threeVersions(t *testing.T) string {
	t.Helper()
	path := integration.EditPath(t)
	for _, v := range seed.EditValues()[:3] {
		integration.Put(t, path, map[string]any{"k": v})
	}
	return path
}

// wantState fails when version of path is not in the state deleted and destroyed.
func wantState(t *testing.T, path string, version int, deleted, destroyed bool) {
	t.Helper()
	if d, x := integration.VersionState(t, path, version); d != deleted || x != destroyed {
		t.Errorf("version %d: deleted %v, destroyed %v; want %v, %v", version, d, x, deleted, destroyed)
	}
}

func TestDeleteUndeleteVersionReal(t *testing.T) {
	path := threeVersions(t)
	tm, f := openRealHistory(t, seed.RootToken, path, 3)
	tm.Send(keyJ)
	f.waitFor(t, "> version 2")
	tm.Send(keyShiftD)
	f.waitFor(t, "Delete version 2?")
	tm.Send(keyY)
	f.waitFor(t, "deleted version 2")
	f.waitFor(t, "> version 2  deleted")
	wantState(t, path, 2, true, false)
	tm.Send(enter)
	f.waitFor(t, "version 2 is deleted")
	tm.Send(keyShiftU)
	f.waitFor(t, "Undelete version 2? y/N")
	tm.Send(keyY)
	f.waitFor(t, "undeleted version 2")
	f.waitFor(t, masked)
	wantState(t, path, 2, false, false)
	finish(t, tm, keyQ)
	noEditValue(t, f)
}

func TestDeleteCurrentVersionReal(t *testing.T) {
	path := threeVersions(t)
	tm, f := startReal(t, seed.RootToken, ui.Options{})
	f.waitFor(t, "secret/")
	openSeedSecret(tm, path)
	f.waitFor(t, "version 3")
	tm.Send(keyShiftD)
	f.waitFor(t, "Delete version 3?")
	tm.Send(keyY)
	f.waitFor(t, "version 3 is deleted")
	wantState(t, path, 3, true, false)
	finish(t, tm, keyQ)
	noEditValue(t, f)
}

func TestVersionActionsDeniedNarrow(t *testing.T) {
	path := threeVersions(t)
	tm, f := openRealHistory(t, seed.NarrowToken, path, 3)
	tm.Send(keyShiftD)
	f.waitFor(t, "Delete version 3?")
	tm.Send(keyY)
	f.waitFor(t, "permission denied: this token cannot delete version 3")
	finish(t, tm, keyQ)
	wantState(t, path, 3, false, false)
}

func TestDestroyVersionReal(t *testing.T) {
	path := threeVersions(t)
	tm, f := openRealHistory(t, seed.RootToken, path, 3)
	down(tm, 2)
	f.waitFor(t, "> version 1")
	tm.Send(keyShiftX)
	f.waitFor(t, "Type 1 and press enter to destroy it.")
	typeText(tm, "1")
	tm.Send(enter)
	f.waitFor(t, "destroyed version 1")
	f.waitFor(t, "> version 1  destroyed")
	wantState(t, path, 1, false, true)
	finish(t, tm, keyQ)
	noEditValue(t, f)
}
