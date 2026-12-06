package ui_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

var keyA = tea.KeyPressMsg{Code: 'a', Text: "a"}

const masked = "••••••••"

// secrets gives the Read result of each path of mount "secret"; other paths have no data.
func secrets(s map[string]bao.Secret) func(context.Context, string, string) (bao.Secret, error) {
	return func(_ context.Context, _, path string) (bao.Secret, error) {
		return s[path], nil
	}
}

// dbSecret has two keys; password sorts first.
var dbSecret = bao.Secret{Version: 1, Data: map[string]any{"username": "VAL-USER-1", "password": "VAL-PASS-2"}}

// openSecret lists app/ with db and types, puts the cursor on db and opens it. read gives the
// Read results.
func openSecret(t *testing.T, read func(context.Context, string, string) (bao.Secret, error)) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	return openSecretWith(t, read, func(c *fakeClient) tea.Model { return ui.New(c, ui.Options{Mounts: []string{"secret"}}) })
}

// openSecretWith is openSecret with the model that newModel makes.
func openSecretWith(t *testing.T, read func(context.Context, string, string) (bao.Secret, error),
	newModel func(*fakeClient) tea.Model,
) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c := browseClient(nil, listing(map[string][]string{"": {"app/"}, "app/": {"db", "types"}}))
	c.read = read
	m, f := record(newModel(c))
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(80, 24))
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "app/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "types")
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/db")
	tm.Send(enter)
	return c, tm, f
}

// noValue fails when a frame holds a value marker of the fake. The message names no value.
func noValue(t *testing.T, f *frames) {
	t.Helper()
	if f.anyContains("VAL-") {
		t.Error("a frame shows a value that the user did not show")
	}
}

func TestSecretMaskedByDefault(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "version 1")
	f.waitFor(t, "password")
	f.waitFor(t, "username")
	f.waitCount(t, masked, 2)
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestSecretShowOne(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	if strings.Contains(f.current(), "VAL-USER-1") {
		t.Error("the username value shows; only the password was shown")
	}
	tm.Send(enter)
	f.waitGone(t, "VAL-PASS-2")
	finish(t, tm, keyQ)
}

func TestSecretShowAll(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyA)
	f.waitFor(t, "VAL-PASS-2")
	f.waitFor(t, "VAL-USER-1")
	tm.Send(keyA)
	f.waitGone(t, "VAL-PASS-2")
	f.waitGone(t, "VAL-USER-1")
	finish(t, tm, keyQ)
}

func TestSecretShowAllWhenOneShown(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	tm.Send(keyA) // one value is hidden: show all
	f.waitFor(t, "VAL-USER-1")
	finish(t, tm, keyQ)
}

func TestSecretHideOnLeave(t *testing.T) {
	c, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	tm.Send(keyH)
	f.waitGone(t, "VAL-PASS-2")
	tm.Send(enter)
	f.waitCount(t, masked, 2)
	last := f.current()
	finish(t, tm, keyQ)
	if strings.Contains(last, "VAL-") {
		t.Error("a value shows after the secret was opened again")
	}
	if n := len(c.readCalls()); n != 2 {
		t.Errorf("Read called %d times; want 2", n)
	}
}

func TestSecretLeaveKeys(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{keyH, keyEsc, {Code: tea.KeyLeft}} {
		t.Run(k.String(), func(t *testing.T) {
			_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
			f.waitFor(t, "password")
			tm.Send(k)
			f.waitGone(t, "password")
			f.waitFor(t, "enter open")
			finish(t, tm, keyQ)
		})
	}
}

func TestSecretKeysSorted(t *testing.T) {
	s := bao.Secret{Version: 1, Data: map[string]any{"kb": "VAL-B", "ka": "VAL-A", "kc": "VAL-C"}}
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": s}))
	f.waitFor(t, "kc")
	last := f.current()
	finish(t, tm, keyQ)
	a, b, c := strings.Index(last, "ka "), strings.Index(last, "kb "), strings.Index(last, "kc ")
	if a < 0 || a >= b || b >= c {
		t.Error("the keys are not sorted ka, kb, kc")
	}
}

// openTypes opens types instead of db.
func openTypes(t *testing.T, s bao.Secret) (*teatest.TestModel, *frames) {
	t.Helper()
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret, "app/types": s}))
	f.waitFor(t, "password")
	tm.Send(keyH)
	f.waitGone(t, "password")
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/types")
	tm.Send(enter)
	return tm, f
}

func TestSecretJSONAndMultiline(t *testing.T) {
	tm, f := openTypes(t, bao.Secret{Version: 1, Data: map[string]any{
		"number":    json.Number("3.5"),
		"obj":       map[string]any{"k": "VAL-OBJ"},
		"multiline": "VAL-L1\nVAL-L2",
	}})
	f.waitFor(t, "multiline")
	tm.Send(keyA)
	f.waitFor(t, `"k": "VAL-OBJ"`)
	f.waitFor(t, "3.5")
	last := f.current()
	finish(t, tm, keyQ)
	l1, l2 := -1, -1
	for i, l := range strings.Split(last, "\n") {
		if strings.Contains(l, "VAL-L1") {
			l1 = i
		}
		if strings.Contains(l, "VAL-L2") {
			l2 = i
		}
	}
	if l1 < 0 || l2 <= l1 {
		t.Errorf("the value of multiline is not on two lines (line %d, line %d)", l1, l2)
	}
}

func TestSecretCleansText(t *testing.T) {
	tm, f := openTypes(t, bao.Secret{Version: 1, Data: map[string]any{"k\x1b[31m": "VAL\x1b]0;x\x07"}})
	f.waitFor(t, "k[31m")
	tm.Send(keyA)
	f.waitFor(t, "VAL]0;x")
	finish(t, tm, keyQ)
	if f.anyContains("\x1b[31m") || f.anyContains("\x1b]0;") {
		t.Error("a frame holds an escape sequence from the server")
	}
}

func TestSecretDeleted(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 2, Deleted: true}}))
	f.waitFor(t, "version 2 is deleted")
	last := f.current()
	finish(t, tm, keyQ)
	if strings.Contains(last, masked) {
		t.Error("a deleted version shows a mask")
	}
}

func TestSecretDestroyed(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 2, Deleted: true, Destroyed: true}}))
	f.waitFor(t, "version 2 is destroyed")
	last := f.current()
	finish(t, tm, keyQ)
	if strings.Contains(last, masked) {
		t.Error("a destroyed version shows a mask")
	}
}

func TestSecretEmpty(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1, Data: map[string]any{}}}))
	f.waitFor(t, "no keys")
	finish(t, tm, keyQ)
}

func TestSecretNilData(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1}}))
	f.waitFor(t, "no keys")
	finish(t, tm, keyQ)
}

func readFails(err error) func(context.Context, string, string) (bao.Secret, error) {
	return func(context.Context, string, string) (bao.Secret, error) { return bao.Secret{}, err }
}

func TestSecretReadDenied(t *testing.T) {
	_, tm, f := openSecret(t, readFails(&bao.Error{Kind: bao.Denied, Op: "read the secret", Status: 403}))
	f.waitFor(t, "permission denied")
	tm.Send(keyH)
	f.waitGone(t, "permission denied")
	f.waitFor(t, "enter open")
	finish(t, tm, keyQ)
	if f.anyContains("read the secret") {
		t.Error("a frame shows the text of the error")
	}
}

func TestSecretNotFound(t *testing.T) {
	_, tm, f := openSecret(t, readFails(&bao.Error{Kind: bao.Other, Op: "read the secret", Status: 404}))
	f.waitFor(t, "no secret at this path")
	tm.Send(keyH)
	f.waitGone(t, "no secret at this path")
	finish(t, tm, keyQ)
}

func TestSecretLoading(t *testing.T) {
	release := make(chan struct{})
	_, tm, f := openSecret(t, func(context.Context, string, string) (bao.Secret, error) {
		<-release
		return dbSecret, nil
	})
	f.waitFor(t, "loading…")
	close(release)
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
}

func TestSecretLateRead(t *testing.T) {
	release := make(chan struct{})
	types := bao.Secret{Version: 1, Data: map[string]any{"tkey": "VAL-T"}}
	_, tm, f := openSecret(t, func(_ context.Context, _, path string) (bao.Secret, error) {
		if path == "app/db" {
			<-release
			return dbSecret, nil
		}
		return types, nil
	})
	f.waitFor(t, "loading…")
	tm.Send(keyH)
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/types")
	tm.Send(enter)
	f.waitFor(t, "tkey")
	close(release)
	time.Sleep(50 * time.Millisecond) // time for the late result to reach the model
	tm.Send(keyJ)                     // a new frame after the late result
	time.Sleep(50 * time.Millisecond)
	last := f.current()
	finish(t, tm, keyQ)
	if !strings.Contains(last, "tkey") || strings.Contains(last, "password") {
		t.Error("the panel does not show the keys of types only")
	}
	if f.anyContains("username") {
		t.Error("a frame shows the keys of db")
	}
}

func TestSecretHelpLine(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "enter show · a show all · y copy · e edit · h back · ? more · q quit")
	tm.Send(keyH)
	f.waitFor(t, "j/k move · enter open")
	finish(t, tm, keyQ)
}

func TestSecretQuit(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	finish(t, tm, ctrlC)
}

func TestSecretLongValueWraps(t *testing.T) {
	long := "VAL-" + strings.Repeat("x", 3996)
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1, Data: map[string]any{"long": long}}}))
	f.waitFor(t, "long")
	tm.Send(keyA)
	f.waitFor(t, "VAL-xxx")
	last := f.current()
	finish(t, tm, keyQ)
	if n := len(strings.Split(strings.TrimSuffix(last, "\n"), "\n")); n != 24 {
		t.Errorf("the frame has %d lines; want 24", n)
	}
	for i, l := range strings.Split(last, "\n") {
		if w := lipgloss.Width(l); w > 80 {
			t.Errorf("line %d is %d cells wide; want at most 80", i, w)
		}
	}
}

func TestSecretManyKeysScroll(t *testing.T) {
	data := map[string]any{}
	for i := range 40 {
		data[fmt.Sprintf("k%02d", i)] = fmt.Sprintf("VAL-%d", i)
	}
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1, Data: data}}))
	f.waitFor(t, "k00")
	for range 39 {
		tm.Send(keyJ)
	}
	f.waitFor(t, "> k39")
	tm.Send(keyK)
	f.waitFor(t, "> k38")
	f.waitFor(t, "k39") // no jump back up
	finish(t, tm, keyQ)
}

func TestSecretResizeKeepsState(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	tm.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
	time.Sleep(50 * time.Millisecond)
	tm.Send(keyJ)
	f.waitFor(t, "> username")
	tm.Send(keyK)
	f.waitFor(t, "> password  VAL-PASS-2")
	finish(t, tm, keyQ)
}

func TestSecretEmptyString(t *testing.T) {
	s := bao.Secret{Version: 1, Data: map[string]any{"empty": ""}}
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": s}))
	f.waitFor(t, "> empty  "+masked)
	tm.Send(enter)
	f.waitGone(t, masked)
	f.waitFor(t, "> empty")
	finish(t, tm, keyQ)
}

func TestSecretSlashAndGIgnored(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	typeText(tm, "/g")
	tm.Send(keyJ)
	f.waitFor(t, "> username")
	last := f.current()
	finish(t, tm, keyQ)
	if strings.Contains(last, "go to:") || strings.Contains(last, "enter keep") {
		t.Error("an input opened in key focus")
	}
}

// openIdle opens db with a fake clock and hideAfter.
func openIdle(t *testing.T, hideAfter time.Duration) (*ui.FakeClock, *teatest.TestModel, *frames) {
	t.Helper()
	clk := ui.NewFakeClock()
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": dbSecret}), func(c *fakeClient) tea.Model {
		return ui.NewWithClock(c, ui.Options{Mounts: []string{"secret"}, HideAfter: hideAfter}, clk)
	})
	return clk, tm, f
}

// stillShown fails when the last frame does not show the password value after a short wait. The
// message names no value.
func stillShown(t *testing.T, f *frames, when string) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	if !strings.Contains(f.current(), "VAL-PASS-2") {
		t.Fatal("the password value is hidden " + when)
	}
}

func TestSecretHideAfterIdle(t *testing.T) {
	clk, tm, f := openIdle(t, 30*time.Second)
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	clk.Advance(29 * time.Second)
	stillShown(t, f, "before the idle time")
	tm.Send(keyJ)
	f.waitFor(t, "> username")
	clk.Advance(29 * time.Second)
	stillShown(t, f, "after the timer of an earlier key")
	clk.Advance(2 * time.Second)
	f.waitGone(t, "VAL-PASS-2")
	if !strings.Contains(f.current(), "> username") {
		t.Error("the cursor is not on username after the idle hide")
	}
	finish(t, tm, keyQ)
	if strings.Contains(f.current(), "VAL-") {
		t.Error("a value shows after the idle hide")
	}
}

// TestSecretOneIdleTimer checks that key presses while a value is shown do not each start a
// timer: one timer waits, and it waits again for the rest of the idle time when it fires early.
func TestSecretOneIdleTimer(t *testing.T) {
	clk, tm, f := openIdle(t, 30*time.Second)
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	for range 10 {
		tm.Send(keyJ)
		tm.Send(keyK)
	}
	f.waitFor(t, "> password")
	time.Sleep(50 * time.Millisecond)
	if n := clk.Waits(); n != 1 {
		t.Errorf("%d timers wait; want 1", n)
	}
	clk.Advance(20 * time.Second)
	tm.Send(keyJ)
	f.waitFor(t, "> username")
	clk.Advance(20 * time.Second) // the timer fires at 30 s; the last key was at 20 s
	stillShown(t, f, "before the idle time after the last key")
	if n := clk.Waits(); n != 1 {
		t.Errorf("%d timers wait after the early timer; want 1", n)
	}
	clk.Advance(10 * time.Second)
	f.waitGone(t, "VAL-PASS-2")
	finish(t, tm, keyQ)
}

func TestSecretDefaultHideAfter(t *testing.T) {
	clk, tm, f := openIdle(t, 0)
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	clk.Advance(29 * time.Second)
	stillShown(t, f, "before the default idle time")
	clk.Advance(time.Second)
	f.waitGone(t, "VAL-PASS-2")
	finish(t, tm, keyQ)
}

func TestCopyHelpLine(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(tea.KeyPressMsg{Code: 'y', Text: "y"})
	f.waitFor(t, "sent password to the clipboard")
	tm.Send(keyJ)
	f.waitFor(t, "y copy")
	finish(t, tm, keyQ)
	noValue(t, f)
}

// helpIsBack fails when the last frame has a key help line with more than the keys h and q.
func helpIsBack(t *testing.T, f *frames) {
	t.Helper()
	last := f.current()
	if !strings.Contains(last, "h back · q quit") || strings.Contains(last, "y copy") {
		t.Error("the help line is not only h back and q quit")
	}
}

func TestSecretShortHelpLine(t *testing.T) {
	deleted := bao.Secret{Version: 2, Deleted: true}
	for name, tc := range map[string]struct {
		read func(context.Context, string, string) (bao.Secret, error)
		want string
	}{
		"deleted":   {secrets(map[string]bao.Secret{"app/db": deleted}), "version 2 is deleted"},
		"empty":     {secrets(map[string]bao.Secret{"app/db": {Version: 1}}), "no keys"},
		"read fail": {readFails(&bao.Error{Kind: bao.Denied, Op: "read the secret", Status: 403}), "permission denied"},
	} {
		t.Run(name, func(t *testing.T) {
			_, tm, f := openSecret(t, tc.read)
			f.waitFor(t, tc.want)
			helpIsBack(t, f)
			finish(t, tm, keyQ)
		})
	}
}

func TestSecretLoadingHelpLine(t *testing.T) {
	release := make(chan struct{})
	_, tm, f := openSecret(t, func(context.Context, string, string) (bao.Secret, error) {
		<-release
		return dbSecret, nil
	})
	f.waitFor(t, "loading…")
	helpIsBack(t, f)
	close(release)
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
}

func TestCopyNoteLongKey(t *testing.T) {
	long := strings.Repeat("k", 200)
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1, Data: map[string]any{long: "VAL-LONG"}}}))
	f.waitFor(t, "kkkk")
	tm.Send(tea.KeyPressMsg{Code: 'y', Text: "y"})
	f.waitFor(t, "sent kkkk")
	for _, line := range strings.Split(f.current(), "\n") {
		if w := lipgloss.Width(line); w > 80 {
			t.Errorf("a line is %d cells wide, want at most 80", w)
		}
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestSecretNegativeHideAfter(t *testing.T) {
	clk, tm, f := openIdle(t, -time.Second)
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	clk.Advance(29 * time.Second)
	stillShown(t, f, "before the default idle time")
	clk.Advance(time.Second)
	f.waitGone(t, "VAL-PASS-2")
	finish(t, tm, keyQ)
}

// TestSecretLongKeysStayDifferent checks that two long keys with the same start look different,
// in the key list and in the note after y.
func TestSecretLongKeysStayDifferent(t *testing.T) {
	s := bao.Secret{Version: 1, Data: map[string]any{
		"database_connection_password_primary": "VAL-P",
		"database_connection_password_replica": "VAL-R",
	}}
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": s}))
	f.waitFor(t, "primary")
	f.waitFor(t, "replica")
	tm.Send(keyJ)
	tm.Send(tea.KeyPressMsg{Code: 'y', Text: "y"})
	f.waitFor(t, "_replica to the clipboard")
	finish(t, tm, keyQ)
	noValue(t, f)
}

// TestSecretHideAfterSleep checks that a value hides within a second after the machine wakes up
// from a sleep that is longer than the idle time: the timers stop during a sleep, the wall clock
// does not.
func TestSecretHideAfterSleep(t *testing.T) {
	clk, tm, f := openIdle(t, 30*time.Second)
	f.waitFor(t, "password")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-2")
	clk.Advance(5 * time.Second)
	stillShown(t, f, "before the sleep")
	clk.Jump(time.Hour)
	clk.Advance(time.Second)
	f.waitGone(t, "VAL-PASS-2")
	finish(t, tm, keyQ)
}

func TestTreeMarkerInKeyFocus(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "version 1")
	// A tree row starts after the left border. The key row of the right panel keeps "> ".
	f.waitFor(t, "│· ")
	if strings.Contains(f.current(), "│> ") {
		t.Errorf("the tree row has \"> \" in key focus:\n%s", f.current())
	}
	tm.Send(keyH)
	f.waitFor(t, "│> ")
	finish(t, tm, keyQ)
}
