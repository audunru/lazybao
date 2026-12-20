package ui_test

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

// openTree lists secret/ and app/ (db, types) and puts the cursor on app/.
func openTree(t *testing.T, opts ui.Options) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	return openTreeWith(t, opts, map[string][]string{"": {"app/"}, "app/": {"db", "types"}})
}

// openTreeWith is openTree with keys as the LIST results; keys must have secret/ with app/ and
// app/ with types.
func openTreeWith(t *testing.T, opts ui.Options, keys map[string][]string) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c := browseClient(nil, listing(keys))
	opts.Mounts = []string{"secret"}
	tm, f := startWith(t, c, opts)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "types")
	return c, tm, f
}

// newPath opens the new-path input, clears it and types path.
func newPath(tm interface{ Send(tea.Msg) }, path string) {
	tm.Send(keyN)
	tm.Send(keyCtrlU)
	typeText(tm, path)
}

func TestNewPathErrors(t *testing.T) {
	_, tm, f := openTree(t, ui.Options{})
	tm.Send(keyN)
	f.waitForPlain(t, "new: secret/app/")
	f.waitFor(t, "enter make")
	// enter with an empty input takes the placeholder: a folder.
	tm.Send(enter)
	f.waitFor(t, "add the secret name")
	for path, msg := range map[string]string{ //nolint:gosec // G101: paths and messages, not credentials.
		"nope/x":        "unknown mount",
		"secret/a//b":   "not a valid path",
		"secret/app/db": "a secret exists here",
		"secret/app/":   "add the secret name",
	} {
		tm.Send(keyCtrlU)
		typeText(tm, path)
		tm.Send(enter)
		f.waitFor(t, msg)
	}
	tm.Send(keyEsc)
	f.waitGone(t, "new: ")
	finish(t, tm, keyQ)
}

func TestNewPathSaveShowsInTree(t *testing.T) {
	c, tm, f := openTree(t, ui.Options{})
	tm.Send(keyN)
	tm.Send(keyTab)
	typeText(tm, "new1")
	f.waitFor(t, "new: secret/app/new1")
	tm.Send(enter)
	f.waitFor(t, "new secret · edit · 0 staged")
	f.waitFor(t, "no keys")
	f.waitFor(t, "n add key")
	if strings.Contains(f.current(), "·       new1") || strings.Contains(f.current(), "·     * new1") {
		t.Error("the tree shows the new path before the save")
	}
	tm.Send(keyS)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == "nothing to save"
	})
	addKey(t, tm, f, "api", "VAL-API")
	f.waitFor(t, "new secret · edit · 1 staged")
	tm.Send(keyS)
	f.waitFor(t, "Save version 1?")
	f.waitFor(t, "added    api")
	tm.Send(keyY)
	f.waitFor(t, "saved version 1")
	f.waitFor(t, "·     * new1")
	tm.Send(keyH)
	f.waitFor(t, ">     * new1")
	finish(t, tm, keyQ)
	writes := c.writeCalls()
	if len(writes) != 1 {
		t.Fatalf("%d writes; want 1", len(writes))
	}
	if w := writes[0]; w.Path != "secret/app/new1" || w.CAS != 0 || len(w.Data) != 1 || w.Data["api"] != "VAL-API" {
		t.Errorf("write of %s with cas %d and %d keys; want secret/app/new1 with cas 0 and the key api", w.Path, w.CAS, len(w.Data))
	}
	// The new node is not typed: a 404 read does not drop it, and no read ran.
	if n := len(c.readCalls()); n != 0 {
		t.Errorf("%d reads; want 0", n)
	}
}

// The folders that the save made are listed: the server has them now.
func TestNewPathNewFolders(t *testing.T) {
	c, tm, f := openTreeWith(t, ui.Options{}, map[string][]string{
		"": {"app/"}, "app/": {"db", "types"}, "fresh/": {"dir/"}, "fresh/dir/": {"s1"},
	})
	newPath(tm, "secret/fresh/dir/s1")
	tm.Send(enter)
	f.waitFor(t, "secret/fresh/dir/s1")
	addKey(t, tm, f, "kk", "VAL-K")
	tm.Send(keyS)
	f.waitFor(t, "Save version 1?")
	tm.Send(keyY)
	f.waitFor(t, "saved version 1")
	f.waitFor(t, "▾ fresh/")
	f.waitFor(t, "▾ dir/")
	f.waitFor(t, "·       * s1")
	waitCalls(t, c, 4)
	finish(t, tm, keyQ)
	// The two LISTs run at the same time, so their order is not fixed.
	got := c.listCalls()[2:]
	slices.Sort(got)
	if !slices.Equal(got, []string{"secret/fresh/", "secret/fresh/dir/"}) {
		t.Errorf("LIST calls after the save %v; want secret/fresh/ and secret/fresh/dir/", got)
	}
}

// A mount that was never listed opens after the save of a new path in it, and is listed, so that
// it does not look like it has only the new secret.
func TestNewPathListsClosedMount(t *testing.T) {
	c := browseClient(nil, listing(map[string][]string{"": {"app/", "other"}, "app/": {"db", "new1"}}))
	tm, f := startWith(t, c, ui.Options{Mounts: []string{"secret"}})
	f.waitFor(t, "▸ secret/")
	newPath(tm, "secret/app/new1")
	tm.Send(enter)
	addKey(t, tm, f, "api", "VAL-API")
	tm.Send(keyS)
	f.waitFor(t, "Save version 1?")
	tm.Send(keyY)
	f.waitFor(t, "saved version 1")
	f.waitFor(t, "    other")
	f.waitFor(t, "        db")
	f.waitFor(t, "·     * new1")
	finish(t, tm, keyQ)
}

func TestNewPathDiscard(t *testing.T) {
	for name, back := range map[string]tea.KeyPressMsg{"esc": keyEsc, "h": keyH} {
		t.Run(name, func(t *testing.T) {
			c, tm, f := openTree(t, ui.Options{})
			// Without changes, esc and h go back to the tree at once.
			newPath(tm, "secret/app/new1")
			tm.Send(enter)
			f.waitFor(t, "new secret · edit")
			tm.Send(back)
			f.waitGone(t, "new secret")
			f.waitFor(t, "g go to path")
			// With changes, they ask first.
			newPath(tm, "secret/app/new1")
			tm.Send(enter)
			f.waitFor(t, "new secret · edit")
			addKey(t, tm, f, "api", "VAL-API")
			tm.Send(back)
			f.waitFor(t, askDiscardText)
			tm.Send(keyY)
			f.waitGone(t, "new secret")
			f.waitFor(t, "g go to path")
			if strings.Contains(f.current(), "new1") {
				t.Error("the tree shows the discarded path")
			}
			finish(t, tm, keyQ)
			if n := len(c.writeCalls()) + len(c.readCalls()); n != 0 {
				t.Errorf("%d requests; want 0", n)
			}
		})
	}
}

func TestNewPathConflict(t *testing.T) {
	c, tm, f := openTree(t, ui.Options{})
	c.write = saveFails(&bao.Error{Kind: bao.Conflict, Op: "save the secret", Status: 400})
	newPath(tm, "secret/app/new1")
	tm.Send(enter)
	addKey(t, tm, f, "api", "VAL-API")
	tm.Send(keyS)
	f.waitFor(t, "Save version 1?")
	tm.Send(keyY)
	f.waitFor(t, "a secret was made at this path after you")
	f.waitFor(t, "new secret · edit · 1 staged")
	quitWithChanges(t, tm)
}

func TestNewPathReadOnly(t *testing.T) {
	_, tm, f := openTree(t, ui.Options{ReadOnly: true})
	tm.Send(keyQuestion)
	// esc clear filter is only in the full help.
	f.waitFor(t, "esc clear filter")
	if strings.Contains(f.current(), "n new secret") {
		t.Error("the help shows n with --read-only")
	}
	tm.Send(keyQuestion)
	tm.Send(keyN)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == readOnlyNote
	})
	if strings.Contains(f.current(), "new: ") {
		t.Error("n opened the new-path input with --read-only")
	}
	// The next key clears the note.
	tm.Send(keyJ)
	f.waitFor(t, "g go to path")
	finish(t, tm, keyQ)
}

// A LIST of the parent folder that started before the save comes back after it, without the new
// secret. Its result is dropped: the folder is listed again after the save, and the new secret
// stays in the tree.
func TestNewPathOldListKeepsNode(t *testing.T) {
	release, done := make(chan struct{}), make(chan struct{})
	var appLists atomic.Int32
	c := browseClient(nil, func(_ context.Context, _, path string) ([]string, error) {
		switch {
		case path == "":
			return []string{"app/"}, nil
		case appLists.Add(1) == 1:
			// The first LIST of app/ started before the write, so it does not have new1.
			defer close(done)
			<-release
			return []string{"db"}, nil
		}
		return []string{"db", "new1"}, nil
	})
	tm, f := startWith(t, c, ui.Options{Mounts: []string{"secret"}})
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "loading…")
	newPath(tm, "secret/app/new1")
	tm.Send(enter)
	addKey(t, tm, f, "api", "VAL-API")
	tm.Send(keyS)
	f.waitFor(t, "Save version 1?")
	tm.Send(keyY)
	f.waitFor(t, "saved version 1")
	waitCalls(t, c, 3)
	f.waitFor(t, "        db")
	close(release)
	<-done
	tm.Send(keyH)
	f.waitFor(t, ">     * new1")
	// More keys give the old result time to come back; the row stays.
	tm.Send(keyK)
	tm.Send(keyJ)
	f.waitFor(t, ">     * new1")
	f.waitFor(t, "        db")
	finish(t, tm, keyQ)
}
