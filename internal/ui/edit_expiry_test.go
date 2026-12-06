package ui_test

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

const (
	keptText = "Your staged changes for secret/app/db are kept. Log in again to save them."
	lostText = "The new token cannot read this secret. The staged changes for password were lost."
)

// expiry is the token of the expiry tests. Token env lives while alive is true, with a TTL of
// 100 ms, so that the check at expiry repeats; after that it is Denied. Token new has a TTL of 1 h;
// when wait is set, its lookup waits until wait is closed.
type expiry struct {
	alive atomic.Bool
	wait  chan struct{}
}

func (e *expiry) lookup(ctx context.Context, token string) (bao.TokenInfo, error) {
	switch {
	case token == "new":
		if e.wait != nil {
			<-e.wait
		}
		return bao.TokenInfo{DisplayName: "new", Policies: []string{"default"}, TTL: time.Hour}, nil
	case token == "env" && e.alive.Load():
		return bao.TokenInfo{DisplayName: "env", Policies: []string{"default"}, TTL: 100 * time.Millisecond}, nil
	}
	return deniedLookup(ctx, token)
}

// readSeq gives the Read results of app/db in order, one for each call, and repeats the last one.
func readSeq(results ...func() (bao.Secret, error)) func(context.Context, string, string) (bao.Secret, error) {
	var mu sync.Mutex
	n := 0
	return func(context.Context, string, string) (bao.Secret, error) {
		mu.Lock()
		i := min(n, len(results)-1)
		n++
		mu.Unlock()
		return results[i]()
	}
}

func readOK(s bao.Secret) func() (bao.Secret, error) {
	return func() (bao.Secret, error) { return s, nil }
}

// openExpiring opens db with the token env of e. The model lists the mounts, so that a new tree
// lists them again.
func openExpiring(t *testing.T, read func(context.Context, string, string) (bao.Secret, error)) (*fakeClient, *expiry, *teatest.TestModel, *frames) {
	t.Helper()
	e := &expiry{}
	e.alive.Store(true)
	c, tm, f := openSecretWith(t, read, func(c *fakeClient) tea.Model {
		c.lookup = e.lookup
		c.mounts = func(context.Context) ([]string, error) { return []string{"secret"}, nil }
		return ui.New(c, ui.Options{})
	})
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	return c, e, tm, f
}

// stageExpiring is openExpiring with a new password staged.
func stageExpiring(t *testing.T, read func(context.Context, string, string) (bao.Secret, error)) (*fakeClient, *expiry, *teatest.TestModel, *frames) {
	t.Helper()
	c, e, tm, f := openExpiring(t, read)
	tm.Send(enter)
	f.waitFor(t, "edit password")
	tm.Send(keyCtrlU)
	typeText(tm, "VAL-NEW-1")
	tm.Send(enter)
	f.waitFor(t, "· edit · 1 staged")
	return c, e, tm, f
}

// expire ends the token env and waits for the login screen.
func expire(t *testing.T, e *expiry, f *frames) {
	t.Helper()
	e.alive.Store(false)
	f.waitFor(t, "Token:")
}

// loginNew logs in with the token new.
func loginNew(t *testing.T, tm *teatest.TestModel, f *frames) {
	t.Helper()
	typeText(tm, "new")
	tm.Send(enter)
	f.waitFor(t, "token: new")
}

// waitReads waits until Read was called n times.
func waitReads(t *testing.T, c *fakeClient, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(c.readCalls()) < n && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := len(c.readCalls()); got < n {
		t.Fatalf("%d reads; want %d", got, n)
	}
}

func TestExpiryKeepsChanges(t *testing.T) {
	c, e, tm, f := stageExpiring(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	expire(t, e, f)
	f.waitFor(t, keptText)
	loginNew(t, tm, f)
	f.waitFor(t, "· edit · 1 staged")
	waitReads(t, c, 2)
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, "saved version 2")
	finish(t, tm, keyQ)
	writes := c.writeCalls()
	if len(writes) != 1 {
		t.Fatalf("%d writes; want 1", len(writes))
	}
	if w := writes[0]; w.CAS != 1 || w.Data["password"] != "VAL-NEW-1" || w.Data["username"] != "VAL-USER-1" {
		t.Errorf("write with cas %d; want cas 1 and the staged data", w.CAS)
	}
	if reads := c.readCalls(); len(reads) != 2 || reads[1] != "secret/app/db" {
		t.Errorf("reads %q; want a second read of secret/app/db", reads)
	}
}

func TestExpiryNewerVersion(t *testing.T) {
	c, e, tm, f := stageExpiring(t, readSeq(readOK(dbSecret), readOK(bao.Secret{Version: 2, Data: dbSecret.Data})))
	c.write = saveFails(&bao.Error{Kind: bao.Conflict, Status: 400})
	expire(t, e, f)
	loginNew(t, tm, f)
	f.waitFor(t, "version 2 is the latest; a save will be refused")
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, "changed after you read version 1")
	quitWithChanges(t, tm)
	if writes := c.writeCalls(); len(writes) != 1 || writes[0].CAS != 1 {
		t.Errorf("writes %d; want 1 with cas 1", len(writes))
	}
}

func TestExpiryNewTokenCannotRead(t *testing.T) {
	denied := func() (bao.Secret, error) { return bao.Secret{}, &bao.Error{Kind: bao.Denied, Status: 403} }
	_, e, tm, f := stageExpiring(t, readSeq(readOK(dbSecret), denied))
	from := f.count()
	expire(t, e, f)
	// The text fits on one line of the right panel.
	tm.Send(tea.WindowSizeMsg{Width: 200, Height: 24})
	loginNew(t, tm, f)
	f.waitFor(t, lostText)
	if strings.Contains(f.current(), "· edit") {
		t.Error("edit mode did not end")
	}
	finish(t, tm, keyQ)
	if f.anySince(from, "VAL-") {
		t.Error("a frame after the stage shows a value")
	}
}

func TestExpiryWithoutChangesNewBrowse(t *testing.T) {
	c, e, tm, f := openExpiring(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "· edit · 0 staged")
	before := c.mountCalls()
	expire(t, e, f)
	if strings.Contains(f.current(), "are kept") {
		t.Error("the login screen says that changes are kept")
	}
	from := f.count()
	loginNew(t, tm, f)
	deadline := time.Now().Add(2 * time.Second)
	for c.mountCalls() <= before && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := c.mountCalls(); n <= before {
		t.Errorf("%d mount lists; want a new list after the login", n)
	}
	finish(t, tm, keyQ)
	if f.anySince(from, "0 staged") {
		t.Error("the secret view stayed after a login without changes")
	}
}

func TestExpiryEditorStaysOpen(t *testing.T) {
	_, e, tm, f := openExpiring(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	tm.Send(enter)
	f.waitFor(t, "edit password")
	tm.Send(keyCtrlU)
	typeText(tm, "typed-x")
	f.waitFor(t, "typed-x")
	expire(t, e, f)
	f.waitFor(t, keptText)
	loginNew(t, tm, f)
	f.waitFor(t, "edit password")
	f.waitFor(t, "typed-x")
	quitWithChanges(t, tm)
}

func TestCtrlCOnLoginWithChangesAsks(t *testing.T) {
	for name, k := range map[string]tea.KeyPressMsg{"y": keyY, "ctrl+c": ctrlC} {
		t.Run(name, func(t *testing.T) {
			_, e, tm, f := stageExpiring(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
			expire(t, e, f)
			tm.Send(ctrlC)
			f.waitFor(t, askQuitText)
			f.waitFor(t, "y yes · any other key: no")
			tm.Send(keyN)
			f.waitGone(t, askQuitText)
			f.waitFor(t, "Token:")
			tm.Send(ctrlC)
			f.waitFor(t, askQuitText)
			finish(t, tm, k)
		})
	}
}

func TestSaveResultDuringLogin(t *testing.T) {
	saved := bao.Secret{Version: 2, Data: map[string]any{"username": "VAL-USER-1", "password": "VAL-NEW-1"}}
	c, e, tm, f := stageExpiring(t, readSeq(readOK(dbSecret), readOK(saved)))
	release := make(chan struct{})
	c.write = func(context.Context, string, string, map[string]any, int) (int, error) {
		<-release
		return 2, nil
	}
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, "saving…")
	expire(t, e, f)
	close(release)
	// The save ended: no changes are left to keep.
	f.waitGone(t, "are kept")
	from := f.count()
	loginNew(t, tm, f)
	f.waitUntil(t, "with the head line version 2", func(frame string) bool { return headLine(frame, "version 2") })
	waitReads(t, c, 2)
	time.Sleep(50 * time.Millisecond) // time for the result of the check read to reach the model
	finish(t, tm, keyQ)
	if f.anySince(from, "is the latest") {
		t.Error("the check read reports the own save as a newer version")
	}
}

func TestSaveDeniedDeadToken(t *testing.T) {
	c, e, tm, f := stageExpiring(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	// The write ends the token, so that the check after the Denied save finds it dead.
	c.write = func(context.Context, string, string, map[string]any, int) (int, error) {
		e.alive.Store(false)
		return 0, &bao.Error{Kind: bao.Denied, Status: 403}
	}
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, "Token:")
	f.waitFor(t, keptText)
	loginNew(t, tm, f)
	f.waitFor(t, "· edit · 1 staged")
	if strings.Contains(f.current(), "cannot write here") {
		t.Error("the Denied text of the dead token stays after the new login")
	}
	quitWithChanges(t, tm)
}

// connectNew stages, ends the token env, and makes the lookup of the token new wait until the
// returned channel is closed. It sends the token new: the model is in the connecting state.
func connectNew(t *testing.T) (chan struct{}, *teatest.TestModel, *frames) {
	t.Helper()
	_, e, tm, f := stageExpiring(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	expire(t, e, f)
	e.wait = make(chan struct{})
	typeText(tm, "new")
	tm.Send(enter)
	f.waitFor(t, "Connecting to")
	f.waitFor(t, keptText)
	return e.wait, tm, f
}

func TestConnectingWithChangesAsks(t *testing.T) {
	release, tm, f := connectNew(t)
	tm.Send(keyQ)
	f.waitFor(t, askQuitText)
	f.waitFor(t, "y yes · any other key: no")
	tm.Send(keyN)
	f.waitGone(t, askQuitText)
	close(release)
	f.waitFor(t, "token: new")
	f.waitFor(t, "· edit · 1 staged")
	quitWithChanges(t, tm)
}

func TestConnectingSecondCtrlCQuits(t *testing.T) {
	release, tm, f := connectNew(t)
	defer close(release)
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	finish(t, tm, ctrlC)
}

func TestConnectingLookupClosesQuestion(t *testing.T) {
	release, tm, f := connectNew(t)
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	close(release)
	f.waitFor(t, "· edit · 1 staged")
	if strings.Contains(f.current(), askQuitText) {
		t.Error("the quit question stays after the login")
	}
	quitWithChanges(t, tm)
}
