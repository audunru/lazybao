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
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

const (
	addr     = "http://bao.test:8200"
	token    = "tok-SECRET-1"
	denied   = "The token is not valid, has expired, or has no permission to look itself up."
	statusCI = "token: ci-deploy · expires in 23h 14m · policies: default, app-read"
)

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	keyQ  = tea.KeyPressMsg{Code: 'q', Text: "q"}
	ciTok = bao.TokenInfo{
		DisplayName: "ci-deploy",
		Policies:    []string{"default", "app-read"},
		TTL:         23*time.Hour + 14*time.Minute,
	}
)

func okLookup(info bao.TokenInfo) func(context.Context, string) (bao.TokenInfo, error) {
	return func(context.Context, string) (bao.TokenInfo, error) { return info, nil }
}

func deniedLookup(context.Context, string) (bao.TokenInfo, error) {
	return bao.TokenInfo{}, &bao.Error{Kind: bao.Denied, Op: "look up the token", Status: 403}
}

func start(t *testing.T, c *fakeClient) (*teatest.TestModel, *frames) {
	t.Helper()
	return startWith(t, c, ui.Options{})
}

func startWith(t *testing.T, c *fakeClient, opts ui.Options) (*teatest.TestModel, *frames) {
	t.Helper()
	m, f := record(ui.New(c, opts))
	return teatest.NewTestModel(t, m, teatest.WithInitialTermSize(80, 24)), f
}

func finish(t *testing.T, tm *teatest.TestModel, key tea.KeyPressMsg) {
	t.Helper()
	tm.Send(key)
	tm.WaitFinished(t, teatest.WithFinalTimeout(time.Second))
}

func TestEnvTokenShowsStatusLine(t *testing.T) {
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: okLookup(ciTok)})
	f.waitFor(t, statusCI)
	finish(t, tm, keyQ)
}

func TestRootTokenNeverExpires(t *testing.T) {
	info := bao.TokenInfo{DisplayName: "root", Policies: []string{"root"}, NoExpiry: true}
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: okLookup(info)})
	f.waitFor(t, "never expires")
	finish(t, tm, keyQ)
}

func TestNoTokenShowsLogin(t *testing.T) {
	c := &fakeClient{addr: addr, lookup: okLookup(ciTok)}
	tm, f := start(t, c)
	f.waitFor(t, "Token:")
	f.waitFor(t, addr)
	finish(t, tm, ctrlC)
	if n := len(c.lookups()); n != 0 {
		t.Errorf("LookupSelf called %d times; want 0", n)
	}
}

func TestLoginSuccess(t *testing.T) {
	c := &fakeClient{addr: addr, lookup: okLookup(ciTok)}
	tm, f := start(t, c)
	f.waitFor(t, "Token:")
	tm.Send(tea.PasteMsg{Content: token})
	tm.Send(enter)
	f.waitFor(t, statusCI)
	finish(t, tm, keyQ)
	if got := c.lookups(); !slices.Equal(got, []string{token}) {
		t.Errorf("lookups = %d calls; want one with the pasted token", len(got))
	}
	if f.anyContains(token) {
		t.Error("a frame shows the token")
	}
}

func TestLoginDeniedClearsField(t *testing.T) {
	c := &fakeClient{addr: addr, lookup: deniedLookup}
	tm, f := start(t, c)
	f.waitFor(t, "Token:")
	tm.Send(tea.PasteMsg{Content: token})
	tm.Send(enter)
	f.waitFor(t, denied)
	tm.Send(enter) // the field is empty now: no second lookup
	finish(t, tm, ctrlC)
	if n := len(c.lookups()); n != 1 {
		t.Errorf("LookupSelf called %d times; want 1", n)
	}
	if f.anyContains(token) {
		t.Error("a frame shows the token")
	}
}

func TestEnvTokenDeniedShowsLogin(t *testing.T) {
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: deniedLookup})
	f.waitFor(t, denied)
	f.waitFor(t, "Token:")
	finish(t, tm, ctrlC)
}

func TestLoginEmptyEnterDoesNothing(t *testing.T) {
	c := &fakeClient{addr: addr, lookup: okLookup(ciTok)}
	tm, f := start(t, c)
	f.waitFor(t, "Token:")
	tm.Send(enter)
	finish(t, tm, ctrlC)
	if n := len(c.lookups()); n != 0 {
		t.Errorf("LookupSelf called %d times; want 0", n)
	}
}

func TestRetryAfterUnreachable(t *testing.T) {
	c := &fakeClient{addr: addr, token: "env", lookup: lookupSeq(unreachableLookup, okLookup(ciTok))}
	tm, f := start(t, c)
	f.waitFor(t, "Token:")
	f.waitFor(t, "enter retry · ctrl+c quit")
	tm.Send(enter)
	f.waitFor(t, statusCI)
	finish(t, tm, keyQ)
	if got := c.lookups(); !slices.Equal(got, []string{"env", "env"}) {
		t.Errorf("lookups = %d calls; want two with the env token", len(got))
	}
}

func TestDeniedClearsToken(t *testing.T) {
	c := &fakeClient{addr: addr, token: "env", lookup: deniedLookup}
	tm, f := start(t, c)
	f.waitFor(t, denied)
	f.waitFor(t, "enter log in · ctrl+c quit")
	if c.HasToken() {
		t.Error("the client has the denied token")
	}
	tm.Send(enter)
	finish(t, tm, ctrlC)
	if n := len(c.lookups()); n != 1 {
		t.Errorf("LookupSelf called %d times; want 1", n)
	}
}

func TestUntrustedClearsToken(t *testing.T) {
	untrusted := func(context.Context, string) (bao.TokenInfo, error) {
		return bao.TokenInfo{}, &bao.Error{Kind: bao.Untrusted, Op: "look up the token"}
	}
	c := &fakeClient{addr: addr, token: "env", lookup: untrusted}
	tm, f := start(t, c)
	f.waitFor(t, "Check BAO_CACERT.")
	f.waitFor(t, "enter log in · ctrl+c quit")
	tm.Send(enter)
	finish(t, tm, ctrlC)
	if n := len(c.lookups()); n != 1 {
		t.Errorf("LookupSelf called %d times; want 1", n)
	}
}

func TestQuitWhileConnecting(t *testing.T) {
	block := func(ctx context.Context, _ string) (bao.TokenInfo, error) {
		<-ctx.Done()
		return bao.TokenInfo{}, ctx.Err()
	}
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: block})
	f.waitFor(t, "Connecting to "+addr)
	finish(t, tm, ctrlC)
}

func TestQOnLoginTypesQ(t *testing.T) {
	c := &fakeClient{addr: addr, lookup: okLookup(ciTok)}
	tm, f := start(t, c)
	f.waitFor(t, "Token:")
	tm.Send(keyQ)
	tm.Send(enter)
	f.waitFor(t, statusCI)
	finish(t, tm, keyQ)
	if got := c.lookups(); !slices.Equal(got, []string{"q"}) {
		t.Errorf("lookups = %q; want one with the token %q", got, "q")
	}
}

func TestQuitWithQ(t *testing.T) {
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: okLookup(ciTok)})
	f.waitFor(t, statusCI)
	finish(t, tm, keyQ)
}

func TestQuitWithCtrlC(t *testing.T) {
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: okLookup(ciTok)})
	f.waitFor(t, statusCI)
	finish(t, tm, ctrlC)
}

func TestViewZeroSize(_ *testing.T) {
	m, _ := ui.New(&fakeClient{addr: addr, lookup: okLookup(ciTok)}, ui.Options{}).Update(tea.WindowSizeMsg{Width: 0, Height: 0})
	_ = m.View()
}

func TestStatusLineRemovesControlChars(t *testing.T) {
	info := bao.TokenInfo{DisplayName: "evil\x1b]52;c;ZZ\x07", Policies: []string{"p\x1b[2J"}, NoExpiry: true}
	tm, f := start(t, &fakeClient{addr: addr, token: "env", lookup: okLookup(info)})
	f.waitFor(t, "never expires")
	finish(t, tm, keyQ)
	if f.anyContains("\x1b") || f.anyContains("\x07") {
		t.Error("a frame holds a control character from the server")
	}
}

// lookupSeq returns the results in order, one for each call, and repeats the last one.
func lookupSeq(results ...func(context.Context, string) (bao.TokenInfo, error)) func(context.Context, string) (bao.TokenInfo, error) {
	var mu sync.Mutex
	n := 0
	return func(ctx context.Context, token string) (bao.TokenInfo, error) {
		mu.Lock()
		i := min(n, len(results)-1)
		n++
		mu.Unlock()
		return results[i](ctx, token)
	}
}

func TestExpiredTokenShowsLogin(t *testing.T) {
	short := bao.TokenInfo{DisplayName: "short", Policies: []string{"default"}, TTL: 100 * time.Millisecond}
	c := &fakeClient{addr: addr, token: "env", lookup: lookupSeq(okLookup(short), deniedLookup)}
	tm, f := start(t, c)
	f.waitFor(t, "token: short")
	f.waitFor(t, denied)
	f.waitFor(t, "Token:")
	finish(t, tm, ctrlC)
	if n := len(c.lookups()); n != 2 {
		t.Errorf("LookupSelf called %d times; want 2 (login, then at expiry)", n)
	}
}

func TestRenewedTokenStaysLoggedIn(t *testing.T) {
	short := bao.TokenInfo{DisplayName: "short", Policies: []string{"default"}, TTL: 100 * time.Millisecond}
	renewed := bao.TokenInfo{DisplayName: "short", Policies: []string{"default"}, TTL: time.Hour}
	c := &fakeClient{addr: addr, token: "env", lookup: lookupSeq(okLookup(short), okLookup(renewed))}
	tm, f := start(t, c)
	f.waitFor(t, "token: short")
	f.waitFor(t, "expires in 1h 0m")
	finish(t, tm, keyQ)
	if f.anyContains("Token:") {
		t.Error("a renewed token was sent to the login screen")
	}
}

func unreachableLookup(context.Context, string) (bao.TokenInfo, error) {
	return bao.TokenInfo{}, &bao.Error{Kind: bao.Unreachable, Op: "look up the token"}
}

func TestRecheckNetworkErrorStaysLoggedIn(t *testing.T) {
	short := bao.TokenInfo{DisplayName: "short", Policies: []string{"default"}, TTL: 100 * time.Millisecond}
	c := &fakeClient{addr: addr, token: "env", lookup: lookupSeq(okLookup(short), unreachableLookup)}
	tm, f := start(t, c)
	f.waitFor(t, "token: short")
	deadline := time.Now().Add(2 * time.Second)
	for len(c.lookups()) < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := len(c.lookups()); n < 2 {
		t.Fatalf("LookupSelf called %d times; want the check at expiry", n)
	}
	time.Sleep(50 * time.Millisecond) // time for the error to reach the model
	finish(t, tm, keyQ)               // q quits only in the ready state; on the login screen it is typed
	if f.anyContains("Token:") {
		t.Error("a network error during the check sent the user to the login screen")
	}
}

func TestStatusLineNarrow(t *testing.T) {
	c := browseClient([]string{"secret"}, nil)
	info := bao.TokenInfo{DisplayName: "token", NoExpiry: true}
	for i := range 12 {
		info.Policies = append(info.Policies, fmt.Sprintf("policy-%d", i+1))
	}
	c.lookup = okLookup(info)
	tm, f := start(t, c)
	// The first size of the program can come after a size sent before the first frame.
	f.waitFor(t, "secret/")
	tm.Send(tea.WindowSizeMsg{Width: 40, Height: 10})
	f.waitUntil(t, "with a status line of 40 cells", func(frame string) bool {
		status, _, _ := strings.Cut(frame, "\n")
		return strings.HasPrefix(status, "lazybao   token: token · never expires") &&
			strings.HasSuffix(status, "…") && maxLineWidth(frame) <= 40
	})
	finish(t, tm, keyQ)
}

func TestStatusLineNarrowKeepsExpiry(t *testing.T) {
	for _, tc := range []struct {
		name string
		ttl  time.Duration
		want string
	}{
		{"token", 768 * time.Hour, "expires in 32d"},
		{"oidc-first.last@example.com-30", 23*time.Hour + 14*time.Minute, "expires in 23h 14m"},
	} {
		c := browseClient([]string{"secret"}, nil)
		c.lookup = okLookup(bao.TokenInfo{DisplayName: tc.name, Policies: []string{"default", "app-read"}, TTL: tc.ttl})
		tm, f := start(t, c)
		f.waitFor(t, "secret/") // see TestStatusLineNarrow
		tm.Send(tea.WindowSizeMsg{Width: 40, Height: 10})
		f.waitUntil(t, "with the expiry "+tc.want+" in a status line of 40 cells", func(frame string) bool {
			status, _, _ := strings.Cut(frame, "\n")
			return strings.HasPrefix(status, "lazybao   token: ") && strings.Contains(status, tc.want) &&
				maxLineWidth(status) <= 40
		})
		finish(t, tm, keyQ)
	}
}
