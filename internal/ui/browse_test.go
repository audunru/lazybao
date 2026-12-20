package ui_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

var (
	keyJ = tea.KeyPressMsg{Code: 'j', Text: "j"}
	keyK = tea.KeyPressMsg{Code: 'k', Text: "k"}
	keyH = tea.KeyPressMsg{Code: 'h', Text: "h"}
	keyL = tea.KeyPressMsg{Code: 'l', Text: "l"}
)

// browseClient is a logged-in fake with the given mounts and List results.
func browseClient(mounts []string, list func(context.Context, string, string) ([]string, error)) *fakeClient {
	return &fakeClient{
		addr:   addr,
		token:  "env",
		lookup: okLookup(ciTok),
		mounts: func(context.Context) ([]string, error) { return mounts, nil },
		list:   list,
	}
}

// listing gives the keys of each path of mount "secret"; other paths have no keys.
func listing(keys map[string][]string) func(context.Context, string, string) ([]string, error) {
	return func(_ context.Context, mount, path string) ([]string, error) {
		if mount != "secret" {
			return nil, nil
		}
		return keys[path], nil
	}
}

func deniedList(context.Context, string, string) ([]string, error) {
	return nil, &bao.Error{Kind: bao.Denied, Op: "list the secrets", Status: 403}
}

// waitCalls waits until List was called n times.
func waitCalls(t *testing.T, c *fakeClient, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(c.listCalls()) < n && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := len(c.listCalls()); got < n {
		t.Fatalf("List called %d times; want %d", got, n)
	}
}

func TestMountsShowAfterLogin(t *testing.T) {
	c := browseClient([]string{"secret", "team/kv"}, nil)
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	f.waitFor(t, "team/kv/")
	finish(t, tm, keyQ)
	if got := c.listCalls(); len(got) != 0 {
		t.Errorf("listCalls = %q; want none", got)
	}
}

func TestOptionMountsSkipDiscovery(t *testing.T) {
	c := browseClient([]string{"other"}, nil)
	tm, f := startWith(t, c, ui.Options{Mounts: []string{"secret"}})
	f.waitFor(t, "secret/")
	finish(t, tm, keyQ)
	if n := c.mountCalls(); n != 0 {
		t.Errorf("mountCalls = %d; want 0", n)
	}
}

func TestMountsErrorShowsHint(t *testing.T) {
	t.Run("denied", func(t *testing.T) {
		c := browseClient(nil, nil)
		c.mounts = func(context.Context) ([]string, error) {
			return nil, &bao.Error{Kind: bao.Denied, Op: "list the mounts", Status: 403}
		}
		tm, f := start(t, c)
		f.waitFor(t, "start lazybao with --mount")
		finish(t, tm, keyQ)
	})
	t.Run("none", func(t *testing.T) {
		tm, f := start(t, browseClient(nil, nil))
		f.waitFor(t, "no KV v2 mounts found")
		finish(t, tm, keyQ)
	})
}

func TestOpenLoadsAgain(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/", "db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	f.waitFor(t, "db")
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/"}) {
		t.Fatalf("listCalls = %q; want [secret/]", got)
	}
	tm.Send(keyH)
	f.waitGone(t, "app/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	waitCalls(t, c, 2)
	tm.Send(enter) // enter on an open and loaded node lists nothing
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/") // the right panel shows the selected folder
	tm.Send(keyL)
	waitCalls(t, c, 3)
	finish(t, tm, keyQ)
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/", "secret/", "secret/app/"}) {
		t.Errorf("listCalls = %q; want [secret/ secret/ secret/app/]", got)
	}
}

// gatedList gives first for the first LIST. Each later LIST waits for release, then gives
// later and err.
func gatedList(first, later []string, err error, release <-chan struct{}) func(context.Context, string, string) ([]string, error) {
	var mu sync.Mutex
	calls := 0
	return func(context.Context, string, string) ([]string, error) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			return first, nil
		}
		<-release
		return later, err
	}
}

func TestReopenMergesNewList(t *testing.T) {
	release := make(chan struct{})
	c := browseClient([]string{"secret"}, gatedList(
		[]string{"app/", "db", "old"}, []string{"app/", "db", "new"}, nil, release))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "old")
	tm.Send(keyH)
	f.waitGone(t, "db")
	tm.Send(enter) // the second LIST waits; the known children show, with no loading row
	waitCalls(t, c, 2)
	f.waitFor(t, "old")
	if last := f.current(); strings.Contains(last, "loading") {
		t.Errorf("a reload shows a loading row:\n%s", last)
	}
	tm.Send(keyJ)
	tm.Send(keyJ)
	f.waitFor(t, ">     db")
	close(release)
	f.waitFor(t, "new")
	f.waitGone(t, "old")
	f.waitFor(t, ">     db")
	finish(t, tm, keyQ)
}

func TestReopenFailedListKeepsChildren(t *testing.T) {
	release := make(chan struct{})
	close(release)
	c := browseClient([]string{"secret"}, gatedList([]string{"db"}, nil,
		&bao.Error{Kind: bao.Unreachable, Op: "list the secrets"}, release))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyH)
	f.waitGone(t, "db")
	tm.Send(enter)
	f.waitFor(t, "not reachable")
	if last := f.current(); !strings.Contains(last, "db") {
		t.Errorf("a failed LIST dropped the known children:\n%s", last)
	}
	finish(t, tm, keyQ)
}

func TestGoToLoadedFolderLists(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/", "db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "db")
	goTo(tm, "secret/")
	tm.Send(enter)
	waitCalls(t, c, 2)
	finish(t, tm, keyQ)
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/", "secret/"}) {
		t.Errorf("listCalls = %q; want [secret/ secret/]", got)
	}
}

func TestCloseMovesToParent(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/", "db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyJ)
	tm.Send(keyJ)
	f.waitFor(t, "secret/db") // the right panel shows the selected secret
	tm.Send(keyH)
	f.waitFor(t, "> ▾ secret/") // the cursor is on the parent, which stays open
	last := f.current()
	finish(t, tm, keyQ)
	if strings.Contains(last, "secret/db") {
		t.Errorf("the right panel still shows secret/db:\n%s", last)
	}
}

func TestDeniedLevel(t *testing.T) {
	tm, f := start(t, browseClient([]string{"secret"}, deniedList))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "permission denied · press g to open a path")
	finish(t, tm, keyQ)
}

func TestEmptyLevel(t *testing.T) {
	tm, f := start(t, browseClient([]string{"secret"}, nil))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "no secrets")
	finish(t, tm, keyQ)
}

func TestLateListAfterClose(t *testing.T) {
	release := make(chan struct{})
	c := browseClient([]string{"secret"}, func(context.Context, string, string) ([]string, error) {
		<-release
		return []string{"app/", "db"}, nil
	})
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "loading…")
	tm.Send(keyH)
	f.waitGone(t, "loading…")
	close(release)
	time.Sleep(50 * time.Millisecond) // time for the late result to reach the model
	tm.Send(enter)                    // lists again; the late result of the first LIST is dropped
	f.waitFor(t, "app/")
	finish(t, tm, keyQ)
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/", "secret/"}) {
		t.Errorf("listCalls = %q; want [secret/ secret/]", got)
	}
}

func TestTreeCleansNames(t *testing.T) {
	tm, f := start(t, browseClient([]string{"evil\x1b[2J"}, nil))
	f.waitFor(t, "evil[2J/")
	finish(t, tm, keyQ)
	if f.anyContains("\x1b[2J") {
		t.Error("a frame holds an escape sequence from the server")
	}
}

func TestTreeCleansKeys(t *testing.T) {
	tm, f := start(t, browseClient([]string{"secret"}, listing(map[string][]string{"": {"bad\x1b[2Jkey"}})))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "bad[2Jkey")
	finish(t, tm, keyQ)
	if f.anyContains("\x1b[2J") {
		t.Error("a frame holds an escape sequence from a key")
	}
}

func TestResizeShowsHiddenRows(t *testing.T) {
	keys := make([]string, 40)
	for i := range keys {
		keys[i] = fmt.Sprintf("s%02d", i)
	}
	tm, f := start(t, browseClient([]string{"secret"}, listing(map[string][]string{"": keys})))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "s00")
	for range 40 {
		tm.Send(keyJ)
	}
	f.waitFor(t, ">     s39")
	f.waitGone(t, "s00")
	tm.Send(tea.WindowSizeMsg{Width: 80, Height: 60})
	f.waitFor(t, "s00")
	finish(t, tm, keyQ)
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	keys := make([]string, 40)
	for i := range keys {
		keys[i] = fmt.Sprintf("s%02d", i)
	}
	tm, f := start(t, browseClient([]string{"secret"}, listing(map[string][]string{"": keys})))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "s00")
	tm.Send(keyJ)
	f.waitFor(t, ">     s00") // the cursor row of s00 in the left panel
	for range 39 {
		tm.Send(keyJ)
	}
	f.waitFor(t, ">     s39")
	if last := f.current(); strings.Contains(last, "s00") {
		t.Errorf("the window did not scroll; s00 still shows:\n%s", last)
	}
	for range 39 {
		tm.Send(keyK)
	}
	f.waitFor(t, ">     s00")
	finish(t, tm, keyQ)
}

func TestRightPanelShowsPath(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/"}, "app/": {"db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/db")
	finish(t, tm, keyQ)
}

func TestTreePanelTitle(t *testing.T) {
	tm, f := start(t, browseClient([]string{"secret"}, nil))
	f.waitFor(t, "┌ secrets ")
	finish(t, tm, keyQ)
}

func TestLongMessageRowIsCut(t *testing.T) {
	tm, f := start(t, browseClient([]string{"secret"}, deniedList))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	// The left panel cuts the row and marks it; the right panel shows the full text, because the
	// cursor is on secret/.
	f.waitFor(t, "      permission denied · pre…│")
	f.waitFor(t, "permission denied · press g to open a path")
	finish(t, tm, keyQ)
}

var keyEsc = tea.KeyPressMsg{Code: tea.KeyEscape}

// typeText sends each rune of s as a key press.
func typeText(tm interface{ Send(tea.Msg) }, s string) {
	for _, r := range s {
		tm.Send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// openApp opens secret/ and app/ (keys db, types) and puts the cursor on secret/.
func openApp(t *testing.T) (*fakeClient, interface{ Send(tea.Msg) }, *frames, func()) {
	t.Helper()
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/", "other"}, "app/": {"db", "types"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "types")
	return c, tm, f, func() { finish(t, tm, keyQ) }
}

func TestFilterKeepsParents(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "db")
	tm.Send(enter)
	f.waitGone(t, "types")
	f.waitFor(t, "app/")
	f.waitFor(t, "┌ secrets /db ")
	if last := f.current(); !strings.Contains(last, "db") || strings.Contains(last, "other") {
		t.Errorf("unexpected frame:\n%s", last)
	}
	done()
}

func TestFilterEscClears(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "db")
	tm.Send(enter)
	f.waitGone(t, "types")
	tm.Send(keyEsc)
	f.waitFor(t, "types")
	f.waitFor(t, "┌ secrets ")
	done()
}

func TestFilterEscKeepsCursorNode(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "types")
	f.waitGone(t, "db")
	f.waitFor(t, ">       types") // the cursor is on types
	tm.Send(keyEsc)
	f.waitFor(t, "db")
	f.waitFor(t, ">       types") // and stays on types
	done()
}

func TestFilterArrowKeepsCursor(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "ty")
	f.waitFor(t, ">       types")
	tm.Send(enter)
	tm.Send(keyK) // from types to app/
	f.waitFor(t, ">   ▾ app/")
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	f.waitFor(t, "enter keep")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyLeft})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight})
	tm.Send(enter)
	f.waitFor(t, "q quit")
	if last := f.current(); !strings.Contains(last, ">   ▾ app/") {
		t.Errorf("the arrow keys moved the cursor:\n%s", last)
	}
	done()
}

func TestHelpLineWhileInputHasFocus(t *testing.T) {
	_, tm, f, done := openApp(t)
	f.waitFor(t, "q quit")
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	f.waitFor(t, "enter keep · esc clear · ctrl+u erase · ctrl+c quit")
	f.waitGone(t, "q quit")
	tm.Send(keyEsc)
	f.waitFor(t, "q quit")
	tm.Send(keyG)
	f.waitFor(t, "enter ok · tab use folder · esc cancel · ctrl+u erase · ctrl+c quit")
	f.waitGone(t, "q quit")
	tm.Send(keyEsc)
	f.waitFor(t, "q quit")
	done()
}

func TestFilterTypesKeys(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "qghjk")
	f.waitFor(t, "/qghjk")
	f.waitFor(t, "no match")
	tm.Send(keyEsc)
	f.waitGone(t, "/qghjk")
	f.waitFor(t, "types")
	done()
}

func TestFilterNoListCall(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/", "db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "app")
	f.waitFor(t, "/app")
	tm.Send(enter)
	finish(t, tm, keyQ)
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/"}) {
		t.Errorf("listCalls = %q; want [secret/]", got)
	}
}

var (
	keyG     = tea.KeyPressMsg{Code: 'g', Text: "g"}
	keyCtrlU = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	keyTab   = tea.KeyPressMsg{Code: tea.KeyTab}
)

// goTo opens the go-to input, clears it and types path.
func goTo(tm interface{ Send(tea.Msg) }, path string) {
	tm.Send(keyG)
	tm.Send(keyCtrlU)
	typeText(tm, path)
}

// deniedExcept denies the LIST of every path but those in keys.
func deniedExcept(keys map[string][]string) func(context.Context, string, string) ([]string, error) {
	return func(_ context.Context, _, path string) ([]string, error) {
		if k, ok := keys[path]; ok {
			return k, nil
		}
		return nil, &bao.Error{Kind: bao.Denied, Op: "list the secrets", Status: 403}
	}
}

func TestGoToPlaceholderIsFolder(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(keyJ) // db
	f.waitFor(t, ">       db")
	tm.Send(keyG)
	f.waitForPlain(t, "go to: secret/app/")
	tm.Send(enter)
	f.waitFor(t, ">   ▾ app/")
	done()
}

func TestGoToTabReplacesText(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(keyG)
	typeText(tm, "x")
	f.waitFor(t, "go to: x")
	tm.Send(keyTab)
	f.waitFor(t, "go to: secret/app/")
	if last := f.current(); strings.Contains(last, "go to: x") || strings.Contains(last, "secret/app/x") {
		t.Errorf("tab did not replace the text:\n%s", last)
	}
	tm.Send(keyEsc)
	done()
}

func TestGoToFullPathFromMount(t *testing.T) {
	c, tm, f, done := openApp(t)
	tm.Send(keyK) // secret/
	f.waitFor(t, "> ▾ secret/")
	tm.Send(keyG)
	typeText(tm, "secret/app/db")
	tm.Send(enter)
	f.waitFor(t, ">       db")
	if last := f.current(); strings.Contains(last, "secret/secret") {
		t.Errorf("the path has the folder twice:\n%s", last)
	}
	done()
	if got := c.listCalls(); slices.Contains(got, "secret/secret/app/") {
		t.Errorf("listCalls = %q; want no secret/secret/app/", got)
	}
}

func TestGoToPlaceholderNarrowShowsEnd(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedList)
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(tea.WindowSizeMsg{Width: 60, Height: 15})
	goTo(tm, "secret/verylongfoldername/another/db")
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyG)
	// The end of the folder is where enter goes: the placeholder is cut at its start.
	f.waitForPlain(t, "go to: …")
	f.waitForPlain(t, "another/")
	tm.Send(keyEsc)
	finish(t, tm, keyQ)
}

func TestGoToPlaceholderFollowsList(t *testing.T) {
	release := make(chan struct{})
	c := browseClient([]string{"secret"}, func(_ context.Context, _, path string) ([]string, error) {
		if path == "" {
			<-release
			return []string{"app/"}, nil
		}
		return nil, nil
	})
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/old/")
	tm.Send(enter)
	f.waitFor(t, ">   ▾ old/")
	tm.Send(keyK)
	tm.Send(enter) // the LIST of secret/ waits; the known child old/ shows no loading row
	waitCalls(t, c, 2)
	tm.Send(keyJ) // old/
	f.waitFor(t, ">   ▾ old/")
	tm.Send(keyG)
	f.waitForPlain(t, "go to: secret/old/")
	close(release) // the LIST removes old/
	f.waitFor(t, "app/")
	f.waitUntil(t, "with the placeholder secret/", func(frame string) bool {
		p := plain(frame)
		return strings.Contains(p, "go to: secret/") && !strings.Contains(p, "old/")
	})
	tm.Send(enter)
	f.waitFor(t, "> ▾ secret/")
	finish(t, tm, keyQ)
	// g lists secret/ again, also when it is loaded.
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/old/", "secret/", "secret/"}) {
		t.Errorf("listCalls = %q; want [secret/old/ secret/ secret/]", got)
	}
}

func TestFilterHasNoPlaceholder(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	f.waitFor(t, "enter keep")
	if p := plain(f.current()); strings.Contains(p, "/secret/app/") {
		t.Errorf("the filter shows the folder as placeholder:\n%s", p)
	}
	tm.Send(keyEsc)
	done()
}

func TestGoToEmptyNoRows(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "zzz")
	tm.Send(enter)
	f.waitFor(t, "no match")
	tm.Send(keyG)
	tm.Send(enter)
	f.waitFor(t, "unknown mount")
	tm.Send(keyEsc)
	done()
}

func TestGoToFolder(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedExcept(map[string][]string{"x/app/": {"db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "permission denied")
	goTo(tm, "secret/x/app/")
	tm.Send(enter)
	f.waitFor(t, "db")
	if last := f.current(); !strings.Contains(last, "app/") {
		t.Errorf("no app/ row:\n%s", last)
	}
	finish(t, tm, keyQ)
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/", "secret/x/app/"}) {
		t.Errorf("listCalls = %q; want [secret/ secret/x/app/]", got)
	}
}

func TestGoToSecret(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedList)
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/a/db")
	tm.Send(enter)
	f.waitFor(t, ">       db")
	f.waitFor(t, "secret/a/db")
	finish(t, tm, keyQ)
	if got := c.listCalls(); len(got) != 0 {
		t.Errorf("listCalls = %q; want none", got)
	}
}

func TestGoToUnknownMount(t *testing.T) {
	_, tm, f, done := openApp(t)
	goTo(tm, "nope/a")
	tm.Send(enter)
	f.waitFor(t, "unknown mount")
	f.waitFor(t, "go to: nope/a")
	tm.Send(keyEsc)
	done()
}

func TestGoToBadPath(t *testing.T) {
	for _, p := range []string{"secret/a//b", "secret/../a"} {
		_, tm, f, done := openApp(t)
		goTo(tm, p)
		tm.Send(enter)
		f.waitFor(t, "not a valid path")
		tm.Send(keyEsc)
		f.waitGone(t, "go to:")
		if last := f.current(); strings.Contains(last, "a/") && !strings.Contains(last, "app/") {
			t.Errorf("tree changed:\n%s", last)
		}
		done()
	}
}

func TestGoToTypesQ(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(keyG)
	tm.Send(keyCtrlU)
	typeText(tm, "q")
	f.waitFor(t, "go to: q")
	tm.Send(keyEsc)
	f.waitGone(t, "go to:")
	done()
}

func TestGoToNarrowThenReopenParent(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedExcept(map[string][]string{"x/app/": {"db"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "permission denied")
	goTo(tm, "secret/x/app/")
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyK) // from app/ to x/
	tm.Send(keyH)
	f.waitGone(t, "db")
	tm.Send(enter)
	waitCalls(t, c, 3)
	f.waitCount(t, "permission denied", 2) // the mount and x/ both show the error
	if last := f.current(); !strings.Contains(last, "app/") {
		t.Errorf("the error of x/ dropped its children:\n%s", last)
	}
	finish(t, tm, keyQ)
}

func TestFilterBackspaceKeepsCursor(t *testing.T) {
	_, tm, f, done := openApp(t)
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "ty")
	f.waitFor(t, ">       types")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	f.waitFor(t, "db")
	if last := f.current(); !strings.Contains(last, ">       types") {
		t.Errorf("an empty filter moved the cursor to another row:\n%s", last)
	}
	tm.Send(keyEsc)
	done()
}

func TestGoToFolderWithoutSlash(t *testing.T) {
	c, tm, f, done := openApp(t)
	tm.Send(keyH) // close app/
	f.waitGone(t, "types")
	goTo(tm, "secret/app")
	tm.Send(enter)
	f.waitFor(t, ">   ▾ app/")
	f.waitFor(t, "types")
	done()
	if got := c.listCalls(); len(got) != 3 || got[2] != "secret/app/" {
		t.Errorf("listCalls = %q; want the two LISTs of openApp and secret/app/", got)
	}
}

func TestEnterListsOpenFolderFromGoTo(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{
		"": {"other", "team/"}, "team/": {"app/", "x"}, "team/app/": {"db"},
	}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/team/app/")
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyK)
	tm.Send(keyK) // from app/ to secret/
	f.waitFor(t, "> ▾ secret/")
	tm.Send(enter)
	f.waitFor(t, "other")
	finish(t, tm, keyQ)
	if got := c.listCalls(); !slices.Equal(got, []string{"secret/team/app/", "secret/"}) {
		t.Errorf("listCalls = %q", got)
	}
}

func TestEnterRetriesFailedOpenFolder(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	c := browseClient([]string{"secret"}, func(context.Context, string, string) ([]string, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return nil, &bao.Error{Kind: bao.Unreachable, Op: "list the secrets"}
		}
		return []string{"db"}, nil
	})
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "not reachable")
	tm.Send(enter)
	f.waitFor(t, "db")
	finish(t, tm, keyQ)
}

func TestEnterOnErrorRowRetries(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	c := browseClient([]string{"secret"}, func(context.Context, string, string) ([]string, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return nil, &bao.Error{Kind: bao.Sealed, Op: "list the secrets", Status: 503}
		}
		return []string{"db"}, nil
	})
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "press enter to try again")
	tm.Send(keyJ) // the message row
	tm.Send(enter)
	f.waitFor(t, "db")
	finish(t, tm, keyQ)
}

func TestCloseUnderFilterMovesToParent(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{
		"": {"app/", "zed/"}, "app/": {"db"}, "zed/": {"db2"},
	}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "zed/")
	tm.Send(keyJ)
	tm.Send(enter) // app/
	f.waitFor(t, "db")
	tm.Send(keyJ)
	tm.Send(keyJ)
	tm.Send(enter) // zed/
	f.waitFor(t, "db2")
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "db")
	tm.Send(enter)
	f.waitFor(t, "q quit")
	tm.Send(keyK) // from db to app/
	f.waitFor(t, ">   ▾ app/")
	tm.Send(keyH)
	f.waitGone(t, "app/")
	if last := f.current(); !strings.Contains(last, "> ▾ secret/") {
		t.Errorf("the cursor did not move to the parent:\n%s", last)
	}
	finish(t, tm, keyQ)
}

func TestGoToTabUsesFolder(t *testing.T) {
	_, tm, f, done := openApp(t)
	f.waitFor(t, ">   ▾ app/")
	tm.Send(keyG)
	tm.Send(keyTab)
	typeText(tm, "db")
	f.waitFor(t, "go to: secret/app/db")
	tm.Send(enter)
	f.waitFor(t, ">       db")
	done()
}

func TestListRemovesGoToTypo(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"app/"}}))
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/ap")
	tm.Send(enter)
	f.waitFor(t, ">     ap")
	tm.Send(keyK) // secret/
	f.waitFor(t, "> ▾ secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	if last := f.current(); strings.Contains(last, " ap ") {
		t.Errorf("the typo row ap is still shown:\n%s", last)
	}
	finish(t, tm, keyQ)
}

func TestListRemovesRowUnderCursor(t *testing.T) {
	release := make(chan struct{})
	c := browseClient([]string{"secret"}, func(_ context.Context, _, path string) ([]string, error) {
		if path == "" {
			<-release
			return []string{"app/"}, nil
		}
		return nil, nil
	})
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/ap")
	tm.Send(enter)
	f.waitFor(t, ">     ap")
	tm.Send(keyK)
	tm.Send(enter) // the LIST of secret/ waits; the known child ap shows no loading row
	waitCalls(t, c, 1)
	tm.Send(keyJ) // ap
	f.waitFor(t, ">     ap")
	close(release)
	f.waitFor(t, "app/")
	f.waitFor(t, "> ▾ secret/")
	finish(t, tm, keyQ)
}

// readError404 is the error of a read of a path with no secret.
var readError404 = &bao.Error{Kind: bao.Other, Op: "read the secret", Status: 404}

func TestGoTo404RemovesTypedPath(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedList)
	c.read = func(context.Context, string, string) (bao.Secret, error) { return bao.Secret{}, readError404 }
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/app/nope")
	tm.Send(enter)
	f.waitFor(t, ">       nope")
	tm.Send(enter)
	f.waitFor(t, "no secret at this path")
	tm.Send(keyH)
	f.waitFor(t, "> ▾ secret/")
	if last := f.current(); strings.Contains(last, "nope") || strings.Contains(last, "app/") {
		t.Errorf("the typed path is still in the tree:\n%s", last)
	}
	finish(t, tm, keyQ)
}

func TestGoTo404KeepsDeniedFolder(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedList)
	c.read = func(context.Context, string, string) (bao.Secret, error) { return bao.Secret{}, readError404 }
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/team/")
	tm.Send(enter)
	f.waitFor(t, "permission denied")
	goTo(tm, "secret/team/typo")
	tm.Send(enter)
	f.waitFor(t, ">       typo")
	tm.Send(enter)
	f.waitFor(t, "no secret at this path")
	tm.Send(keyH)
	f.waitFor(t, ">   ▾ team/")
	if strings.Contains(f.current(), "typo") {
		t.Errorf("typo is still in the tree:\n%s", f.current())
	}
	finish(t, tm, keyQ)
}

func TestGoToDeniedReadKeepsTypedPath(t *testing.T) {
	c := browseClient([]string{"secret"}, deniedList)
	c.read = func(context.Context, string, string) (bao.Secret, error) {
		return bao.Secret{}, &bao.Error{Kind: bao.Denied, Op: "read the secret", Status: 403}
	}
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	goTo(tm, "secret/app/nope")
	tm.Send(enter)
	f.waitFor(t, ">       nope")
	tm.Send(enter)
	f.waitFor(t, "permission denied")
	tm.Send(keyH)
	f.waitFor(t, ">       nope")
	f.waitFor(t, "▾ app/")
	finish(t, tm, keyQ)
}

func TestListedSecret404Stays(t *testing.T) {
	c := browseClient([]string{"secret"}, listing(map[string][]string{"": {"db"}}))
	c.read = func(context.Context, string, string) (bao.Secret, error) { return bao.Secret{}, readError404 }
	tm, f := start(t, c)
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "db")
	tm.Send(keyJ)
	f.waitFor(t, ">     db")
	tm.Send(enter)
	f.waitFor(t, "no secret at this path")
	tm.Send(keyH)
	f.waitFor(t, ">     db")
	finish(t, tm, keyQ)
}

func TestHelpNarrow(t *testing.T) {
	_, tm, f, done := openApp(t)
	for _, size := range []tea.WindowSizeMsg{{Width: 60, Height: 15}, {Width: 40, Height: 10}} {
		tm.Send(size)
		// The help line is cut at the width and ends in "…".
		f.waitUntil(t, fmt.Sprintf("with a help line cut at %d cells", size.Width), func(frame string) bool {
			help := lastLine(frame)
			return strings.HasSuffix(help, " …") && maxLineWidth(help) <= size.Width
		})
	}
	done()
}

func TestTitlePosition(t *testing.T) {
	tm, f := start(t, manyClient(39))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "item1")
	tm.Send(keyJ)
	tm.Send(keyJ)
	f.waitFor(t, "┌ secrets 3/40 ")
	finish(t, tm, keyQ)
}

func TestTitlePositionFilter(t *testing.T) {
	tm, f := start(t, manyClient(39))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "item1")
	tm.Send(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(tm, "item3")
	// secret/ and the 11 matches: item3 and item30 to item39.
	f.waitFor(t, "/12 ")
	f.waitFor(t, "┌ secrets /item3 ")
	tm.Send(keyEsc)
	finish(t, tm, keyQ)
}

// A text wider than the left panel scrolls in the go-to and filter inputs: the end, where the
// cursor is, stays visible.
func TestTreeInputLongTextScrolls(t *testing.T) {
	_, tm, f := openTree(t, ui.Options{})
	long := strings.Repeat("x", 60) + "END"
	for _, open := range []tea.KeyPressMsg{keyG, {Code: '/', Text: "/"}} {
		tm.Send(open)
		typeText(tm, long)
		f.waitFor(t, "xEND")
		tm.Send(keyEsc)
		f.waitGone(t, "xEND")
	}
	finish(t, tm, keyQ)
}
