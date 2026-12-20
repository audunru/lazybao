package ui_test

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

const (
	askDeleteDB  = "Delete secret/app/db and all its versions?"
	typeDB       = "Type secret/app/db and press enter to delete it."
	deletedDB    = "deleted secret/app/db"
	onlySecretTx = "only a secret can be deleted"
)

// openDeleteTree shows secret/ → app/ → api, db, web in a window wide enough that the question
// does not wrap, with the cursor on db. keys gives the List results before and after the first
// delete; nil after keeps the keys.
func openDeleteTree(t *testing.T, opts ui.Options, before, after map[string][]string,
	setup func(c *fakeClient),
) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c := browseClient(nil, nil)
	c.list = func(ctx context.Context, mount, path string) ([]string, error) {
		if after != nil && len(c.deletePathCalls()) > 0 {
			return listing(after)(ctx, mount, path)
		}
		return listing(before)(ctx, mount, path)
	}
	if setup != nil {
		setup(c)
	}
	opts.Mounts = []string{"secret"}
	m, f := record(ui.New(c, opts))
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(160, 40))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "  db")
	for _, k := range before["app/"] {
		if k == "db" {
			break
		}
		tm.Send(keyJ)
	}
	tm.Send(keyJ)
	f.waitFor(t, "> "+strings.Repeat(" ", 4)+"  db")
	return c, tm, f
}

var appKeys = map[string][]string{"": {"app/"}, "app/": {"api", "db", "web"}}

func TestDeletePathTypedPath(t *testing.T) {
	c, tm, f := openDeleteTree(t, ui.Options{}, appKeys,
		map[string][]string{"": {"app/"}, "app/": {"api", "web"}}, nil)
	listed := len(c.listCalls())
	tm.Send(keyD)
	f.waitFor(t, askDeleteDB)
	f.waitFor(t, "The secret, all its versions and its metadata")
	f.waitFor(t, typeDB)
	f.waitFor(t, "enter delete")
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == deletedDB
	})
	f.waitFor(t, ">   ▾ app/")
	f.waitGone(t, "  db")
	f.waitFor(t, "api")
	f.waitFor(t, "web")
	if got := c.deletePathCalls(); !slices.Equal(got, []string{"secret/app/db"}) {
		t.Errorf("deletes = %v", got)
	}
	waitCalls(t, c, listed+2)
	got := c.listCalls()[listed:]
	slices.Sort(got)
	if !slices.Equal(got, []string{"secret/", "secret/app/"}) {
		t.Errorf("lists after the delete = %v; want secret/ and secret/app/", got)
	}
	finish(t, tm, keyQ)
}

func TestDeletePathEmptiesFolder(t *testing.T) {
	c, tm, f := openDeleteTree(t, ui.Options{},
		map[string][]string{"": {"app/"}, "app/": {"db"}}, map[string][]string{}, nil)
	tm.Send(keyD)
	f.waitFor(t, typeDB)
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, deletedDB)
	f.waitGone(t, "▾ app/")
	f.waitFor(t, "> ▾ secret/")
	if got := c.deletePathCalls(); len(got) != 1 {
		t.Errorf("deletes = %v", got)
	}
	finish(t, tm, keyQ)
}

func TestDeletePathWrongTextDeletesNothing(t *testing.T) {
	c, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, nil)
	for _, text := range []string{"app/db", "db", ""} {
		tm.Send(keyD)
		f.waitFor(t, typeDB)
		typeText(tm, text)
		tm.Send(enter)
		f.waitUntil(t, "with the note in the help line", func(frame string) bool {
			return lastLine(frame) == "nothing deleted"
		})
		f.waitGone(t, typeDB)
	}
	finish(t, tm, keyQ)
	if got := c.deletePathCalls(); len(got) != 0 {
		t.Errorf("deletes = %v; want none", got)
	}
}

func TestDeletePathEscCancels(t *testing.T) {
	c, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, nil)
	tm.Send(keyD)
	f.waitFor(t, typeDB)
	typeText(tm, "secret/app/db")
	tm.Send(keyEsc)
	f.waitGone(t, typeDB)
	f.waitFor(t, "secret/app/db")
	finish(t, tm, keyQ)
	if got := c.deletePathCalls(); len(got) != 0 {
		t.Errorf("deletes = %v; want none", got)
	}
}

func TestDeletePathTypesQ(t *testing.T) {
	_, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, nil)
	tm.Send(keyD)
	f.waitFor(t, typeDB)
	typeText(tm, "q?")
	f.waitForPlain(t, "> q?")
	tm.Send(keyEsc)
	f.waitGone(t, typeDB)
	finish(t, tm, keyQ)
}

func TestDeletePathOnlySecrets(t *testing.T) {
	c, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, nil)
	for _, row := range []string{">   ▾ app/", "> ▾ secret/"} {
		tm.Send(keyK)
		if row == ">   ▾ app/" {
			tm.Send(keyK)
		}
		f.waitFor(t, row)
		tm.Send(keyD)
		f.waitUntil(t, "with the note in the help line", func(frame string) bool {
			return lastLine(frame) == onlySecretTx
		})
		if strings.Contains(f.current(), "and press enter to delete it") {
			t.Errorf("d on %q opened the question", row)
		}
	}
	finish(t, tm, keyQ)
	if got := c.deletePathCalls(); len(got) != 0 {
		t.Errorf("deletes = %v; want none", got)
	}
}

func TestDeletePathReadOnly(t *testing.T) {
	c, tm, f := openDeleteTree(t, ui.Options{ReadOnly: true}, appKeys, nil, nil)
	tm.Send(keyQuestion)
	// esc clear filter is only in the full help.
	f.waitFor(t, "esc clear filter")
	if strings.Contains(f.current(), "delete secret") {
		t.Error("the help shows d with --read-only")
	}
	tm.Send(keyQuestion)
	tm.Send(keyD)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == readOnlyNote
	})
	if strings.Contains(f.current(), "and press enter to delete it") {
		t.Error("d opened the question with --read-only")
	}
	finish(t, tm, keyQ)
	if got := c.deletePathCalls(); len(got) != 0 {
		t.Errorf("deletes = %v; want none", got)
	}
}

// d diff stays in the help of the history with --read-only: it has the same key as d in the tree.
func TestDeletePathReadOnlyKeepsDiffHelp(t *testing.T) {
	_, tm, f := openHistory(t, histCurrent, ui.Options{ReadOnly: true})
	tm.Send(keyQuestion)
	// j/k move is only in the full help.
	f.waitFor(t, "j/k move")
	if !strings.Contains(f.current(), "d diff") {
		t.Error("the full help of the history hides d diff with --read-only")
	}
	finish(t, tm, keyQ)
}

func TestDeletePathFullHelp(t *testing.T) {
	_, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, nil)
	if strings.Contains(lastLine(f.current()), "delete secret") {
		t.Error("the short help shows d")
	}
	tm.Send(keyQuestion)
	f.waitFor(t, "d delete secret")
	finish(t, tm, keyQ)
}

func TestDeletePathKeysWhileRunning(t *testing.T) {
	release := make(chan struct{})
	c, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, func(c *fakeClient) {
		c.deletePath = func(context.Context, string, string) error {
			<-release
			return nil
		}
	})
	tm.Send(keyD)
	f.waitFor(t, typeDB)
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, "deleting secret/app/db…")
	from := f.count()
	// q does nothing while the delete runs.
	for _, k := range []tea.KeyPressMsg{keyJ, keyG, keyD, keyQ} {
		tm.Send(k)
	}
	close(release)
	f.waitFor(t, deletedDB)
	// A j that moved the cursor to web would leave it there; else it goes to the parent of db.
	f.waitFor(t, ">   ▾ app/")
	for _, s := range []string{"go to: ", typeDB} {
		if f.anySince(from, s) {
			t.Errorf("a key opened %q while the delete runs", s)
		}
	}
	if got := c.deletePathCalls(); len(got) != 1 {
		t.Errorf("deletes = %v; want one", got)
	}
	finish(t, tm, keyQ)
}

func TestDeletePathDenied(t *testing.T) {
	var lookups atomic.Int32
	c, tm, f := openDeleteTree(t, ui.Options{}, appKeys, nil, func(c *fakeClient) {
		c.deletePath = func(context.Context, string, string) error {
			return &bao.Error{Kind: bao.Denied, Op: "delete the secret", Status: 403}
		}
		ok := c.lookup
		c.lookup = func(ctx context.Context, token string) (bao.TokenInfo, error) {
			lookups.Add(1)
			return ok(ctx, token)
		}
	})
	before := lookups.Load()
	tm.Send(keyD)
	f.waitFor(t, typeDB)
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, "permission denied: this token cannot delete secret/app/db")
	f.waitFor(t, "  db")
	deadline := time.Now().Add(2 * time.Second)
	for lookups.Load() == before && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if lookups.Load() == before {
		t.Error("no token check after a denied delete")
	}
	finish(t, tm, keyQ)
	if got := c.deletePathCalls(); len(got) != 1 {
		t.Errorf("deletes = %v", got)
	}
}

func TestDeletePathInSummary(t *testing.T) {
	_, tm, f := openDeleteTree(t, ui.Options{}, appKeys,
		map[string][]string{"": {"app/"}, "app/": {"api", "web"}}, nil)
	tm.Send(keyD)
	f.waitFor(t, typeDB)
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, deletedDB)
	final := finalInner(t, tm, keyQ)
	if s := ui.Summary(final, nil); !strings.Contains(s, "secret/app/db") {
		t.Errorf("Summary = %q; want secret/app/db", s)
	}
}

// A text wider than the right panel scrolls in the field: it stays one line, and the panel keeps
// its size.
func TestDeletePathLongTextScrolls(t *testing.T) {
	c := browseClient(nil, listing(appKeys))
	tm, f := startWith(t, c, ui.Options{Mounts: []string{"secret"}})
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "web")
	tm.Send(keyJ)
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/db")
	tm.Send(keyD)
	f.waitFor(t, "enter delete")
	typeText(tm, strings.Repeat("x", 70))
	f.waitUntil(t, "with the end of the text in the field", func(frame string) bool {
		return strings.Contains(frame, strings.Repeat("x", 30))
	})
	frame := f.current()
	n := 0
	for l := range strings.SplitSeq(frame, "\n") {
		if strings.Contains(l, "xxxxxxxxxx") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the text is on %d lines; want 1:\n%s", n, frame)
	}
	if w := maxLineWidth(frame); w > 80 {
		t.Errorf("a line is %d cells wide; want at most 80", w)
	}
	tm.Send(keyEsc)
	finish(t, tm, keyQ)
}

// A folder that was never listed (g opened it) is not listed after a delete: its LIST can be
// denied, and it had no list to refresh. A typed folder that the delete leaves empty goes.
func TestDeletePathSkipsUnlistedFolders(t *testing.T) {
	c := browseClient(nil, func(_ context.Context, _, p string) ([]string, error) {
		if p == "" {
			return deniedList(context.Background(), "secret", p)
		}
		return listing(appKeys)(context.Background(), "secret", p)
	})
	tm, f := startWith(t, c, ui.Options{Mounts: []string{"secret"}})
	f.waitFor(t, "secret/")
	tm.Send(keyG)
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, "secret/app/db")
	from := f.count()
	tm.Send(keyD)
	f.waitFor(t, "enter delete")
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, deletedDB)
	f.waitGone(t, "▾ app/")
	if f.anySince(from, "permission denied") {
		t.Error("a LIST of a folder that was never listed shows permission denied")
	}
	if got := c.listCalls(); len(got) != 0 {
		t.Errorf("lists = %v; want none", got)
	}
	finish(t, tm, keyQ)
}
