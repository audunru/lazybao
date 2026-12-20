package ui_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
)

var keyF = tea.KeyPressMsg{Code: 'f', Text: "f"}

// searchKeys is the tree of the search tests: secret/ → app/ → api/ → keys, app/db, and top.
var searchKeys = map[string][]string{"": {"app/", "top"}, "app/": {"api/", "db"}, "app/api/": {"keys"}}

// searchData is the data of the secrets of searchKeys. Each value is a unique string.
var searchData = map[string]bao.Secret{
	"app/db":       dbSecret,
	"app/api/keys": {Version: 1, Data: map[string]any{"token": "VAL-TOKEN-3"}}, //nolint:gosec // G101: test data, not a credential.
	"top":          {Version: 1, Data: map[string]any{"note": "VAL-NOTE-4"}},
}

// searchValues are all the values of searchData.
var searchValues = []string{"VAL-USER-1", "VAL-PASS-2", "VAL-TOKEN-3", "VAL-NOTE-4"}

// searchClient is a logged-in fake with searchKeys and searchData.
func searchClient() *fakeClient {
	c := browseClient([]string{"secret"}, listing(searchKeys))
	c.read = func(_ context.Context, _, path string) (bao.Secret, error) { return searchData[path], nil }
	return c
}

// gatedRead is read, but the read of path waits until release is closed or the context ends.
func gatedRead(read func(context.Context, string, string) (bao.Secret, error), path string,
	release <-chan struct{},
) func(context.Context, string, string) (bao.Secret, error) {
	return func(ctx context.Context, mount, p string) (bao.Secret, error) {
		if p == path {
			select {
			case <-release:
			case <-ctx.Done():
				return bao.Secret{}, ctx.Err()
			}
		}
		return read(ctx, mount, p)
	}
}

// findFrom starts with the cursor on secret/, presses f, types query and presses enter.
func findFrom(t *testing.T, c *fakeClient, query string) (*teatest.TestModel, *frames) {
	t.Helper()
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(keyF)
	f.waitFor(t, "┌ find in secret/ ")
	typeText(tm, query)
	tm.Send(enter)
	return tm, f
}

func TestSearchFindsKeyNames(t *testing.T) {
	c := searchClient()
	tm, f := findFrom(t, c, "PASS")
	f.waitFor(t, "> app/db")
	f.waitFor(t, "┌ find PASS 1/1 ")
	f.waitFor(t, "3 secrets read")
	f.waitFor(t, "password")
	if strings.Contains(f.current(), "username") {
		t.Errorf("the right panel shows a key that does not match:\n%s", f.current())
	}
	if got, want := c.listCalls(), []string{"secret/", "secret/app/", "secret/app/api/"}; !slices.Equal(got, want) {
		t.Errorf("List calls = %q, want %q", got, want)
	}
	if got, want := c.readCalls(), []string{"secret/app/api/keys", "secret/app/db", "secret/top"}; !slices.Equal(got, want) {
		t.Errorf("Read calls = %q, want %q", got, want)
	}
	finish(t, tm, keyQ)
}

func TestSearchScopeIsFolderOfCursor(t *testing.T) {
	c := searchClient()
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyJ)
	tm.Send(keyJ)
	f.waitFor(t, ">       db")
	listed := len(c.listCalls())
	tm.Send(keyF)
	f.waitFor(t, "┌ find in secret/app/ ")
	typeText(tm, "PASS")
	tm.Send(enter)
	f.waitFor(t, "> db")
	f.waitFor(t, "2 secrets read")
	if got := c.listCalls()[listed:]; len(got) == 0 || got[0] != "secret/app/" {
		t.Errorf("List calls of the search = %q, want secret/app/ first", got)
	}
	if slices.Contains(c.readCalls(), "secret/top") {
		t.Error("the search read secret/top, outside the folder of the cursor")
	}
	finish(t, tm, keyQ)
}

func TestSearchNoMatch(t *testing.T) {
	tm, f := findFrom(t, searchClient(), "zzz")
	f.waitFor(t, "no key name matches")
	f.waitFor(t, "3 secrets read")
	f.waitFor(t, "┌ find zzz ")
	finish(t, tm, keyQ)
}

func TestSearchSkipsDeletedVersion(t *testing.T) {
	c := searchClient()
	c.read = func(_ context.Context, _, path string) (bao.Secret, error) {
		if path == "app/db" {
			return bao.Secret{Version: 2, Deleted: true}, nil
		}
		return searchData[path], nil
	}
	tm, f := findFrom(t, c, "PASS")
	f.waitFor(t, "no key name matches")
	f.waitFor(t, "3 secrets read")
	if strings.Contains(f.current(), "not readable") {
		t.Errorf("a deleted version counts as not readable:\n%s", f.current())
	}
	finish(t, tm, keyQ)
}

func TestSearchEmptyQuery(t *testing.T) {
	c := searchClient()
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(keyF)
	f.waitFor(t, "enter search")
	tm.Send(enter)
	typeText(tm, "x")
	f.waitFor(t, "key: x")
	f.waitFor(t, "enter search")
	if got := c.listCalls(); len(got) != 0 {
		t.Errorf("enter on an empty input listed %q", got)
	}
	tm.Send(keyEsc)
	f.waitFor(t, "┌ secrets ")
	finish(t, tm, keyQ)
}

func TestSearchEscClosesList(t *testing.T) {
	c := searchClient()
	release := make(chan struct{})
	c.read = gatedRead(c.read, "app/db", release)
	tm, f := findFrom(t, c, "o")
	f.waitFor(t, "> app/api/keys")
	waitReads(t, c, 2)
	tm.Send(keyEsc)
	f.waitFor(t, "┌ secrets ")
	f.waitFor(t, "> ▸ secret/")
	close(release)
	time.Sleep(100 * time.Millisecond)
	if slices.Contains(c.readCalls(), "secret/top") {
		t.Error("the search went on after esc")
	}
	if strings.Contains(f.current(), "app/db") {
		t.Errorf("a hit shows after esc:\n%s", f.current())
	}
	finish(t, tm, keyQ)
}

func TestSearchNoValues(t *testing.T) {
	tm, f := findFrom(t, searchClient(), "o")
	f.waitFor(t, "3 secrets read")
	f.waitFor(t, "┌ find o 1/3 ")
	tm.Send(keyJ)
	tm.Send(keyJ)
	f.waitFor(t, "> top")
	for _, v := range searchValues {
		if f.anyContains(v) {
			t.Errorf("a frame holds the value %q", v)
		}
	}
	finish(t, tm, keyQ)
}

func TestSearchTypesQ(t *testing.T) {
	tm, f := start(t, searchClient())
	f.waitFor(t, "secret/")
	tm.Send(keyF)
	f.waitFor(t, "enter search")
	typeText(tm, "q?")
	f.waitFor(t, "key: q?")
	tm.Send(keyEsc)
	f.waitFor(t, "┌ secrets ")
	finish(t, tm, keyQ)
}

func TestSearchCleansNames(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"t\x07op"}}))
	c.read = func(context.Context, string, string) (bao.Secret, error) {
		return bao.Secret{Version: 1, Data: map[string]any{"na\x07me": "VAL-NAME-5"}}, nil
	}
	tm, f := findFrom(t, c, "na")
	f.waitFor(t, "> top")
	f.waitFor(t, "name")
	if f.anyContains("\x07") {
		t.Error("a frame holds a control character from the server")
	}
	finish(t, tm, keyQ)
}

func TestSearchHelp(t *testing.T) {
	tm, f := start(t, searchClient())
	f.waitFor(t, "secret/")
	tm.Send(keyQuestion)
	f.waitFor(t, "f find key")
	tm.Send(keyQuestion)
	f.waitFor(t, "? more")
	tm.Send(keyF)
	f.waitFor(t, "enter search · esc cancel · ctrl+u erase · ctrl+c quit")
	typeText(tm, "o")
	tm.Send(enter)
	f.waitFor(t, "enter open")
	f.waitFor(t, "esc back")
	finish(t, tm, keyQ)
}

func TestSearchOpenHit(t *testing.T) {
	tm, f := findFrom(t, searchClient(), "USER")
	f.waitFor(t, "> app/db")
	f.waitFor(t, "3 secrets read")
	tm.Send(enter)
	// password sorts first, so the cursor is on username only when the search put it there.
	f.waitFor(t, "> username")
	f.waitFor(t, "· app/db")
	if f.anyContains("VAL-USER-1") || f.anyContains("VAL-PASS-2") {
		t.Error("a value shows after the open")
	}
	tm.Send(keyH)
	f.waitFor(t, "> app/db")
	f.waitFor(t, "┌ find USER 1/1 ")
	finish(t, tm, keyQ)
}

func TestSearchOpenWhileRunning(t *testing.T) {
	c := searchClient()
	release := make(chan struct{})
	c.read = gatedRead(c.read, "top", release)
	tm, f := findFrom(t, c, "o")
	f.waitFor(t, "app/db")
	waitReads(t, c, 3)
	tm.Send(keyJ)
	f.waitFor(t, "> app/db")
	tm.Send(enter)
	f.waitFor(t, "> password")
	close(release)
	tm.Send(keyH)
	f.waitFor(t, "┌ find o 2/3 ")
	f.waitFor(t, "  top")
	finish(t, tm, keyQ)
}
