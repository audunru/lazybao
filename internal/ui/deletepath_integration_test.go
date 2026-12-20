//go:build integration

package ui_test

import (
	"path"
	"regexp"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

var cursorOnDB = regexp.MustCompile(`│>\s+db\s+│`)

// deleteReal writes 2 versions of a secret db in a folder of its own, deletes it in the tree with
// token, and returns its path, the model and the frames.
func deleteReal(t *testing.T, token string) (string, *teatest.TestModel, *frames) {
	t.Helper()
	p := integration.EditPath(t) + "/db"
	for _, v := range seed.EditValues()[:2] {
		integration.Put(t, p, map[string]any{"k": v})
	}
	tm, f := startReal(t, token, ui.Options{})
	f.waitFor(t, "secret/")
	goTo(tm, "secret/"+p)
	tm.Send(enter)
	// The right panel wraps the long path, so wait for the cursor on the db row.
	f.waitUntil(t, "with the cursor on db", cursorOnDB.MatchString)
	tm.Send(keyD)
	f.waitFor(t, "enter delete")
	typeText(tm, "secret/"+p)
	tm.Send(enter)
	t.Cleanup(func() { finish(t, tm, keyQ) })
	return p, tm, f
}

func TestDeletePathReal(t *testing.T) {
	p, tm, f := deleteReal(t, seed.RootToken)
	f.waitFor(t, "deleted secret/")
	if integration.Exists(t, p) {
		t.Error("the secret exists after the delete")
	}
	// The folder of db held only db, so it goes too. The note holds its name: j clears it.
	folder := path.Base(path.Dir(p)) + "/"
	tm.Send(keyJ)
	f.waitGone(t, folder)
}

func TestDeletePathDeniedNarrow(t *testing.T) {
	p, _, f := deleteReal(t, seed.NarrowToken)
	f.waitFor(t, "permission denied: this token cannot delete secret/")
	if !integration.Exists(t, p) {
		t.Error("the secret is gone after a denied delete")
	}
}
