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

var (
	keyShiftD = tea.KeyPressMsg{Code: 'D', Text: "D"}
	keyShiftU = tea.KeyPressMsg{Code: 'U', Text: "U"}
)

const askDeleteV1 = "Delete version 1? It can be undeleted later."

// openActed opens db at version 1. After the first version action, a read gives version 1 as
// deleted.
func openActed(t *testing.T, opts ui.Options) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	opts.Mounts = []string{"secret"}
	c, tm, f := openSecretWith(t, nil, func(c *fakeClient) tea.Model {
		c.read = func(context.Context, string, string) (bao.Secret, error) {
			if len(c.versionOpCalls()) > 0 {
				return bao.Secret{Version: 1, Deleted: true}, nil
			}
			return dbSecret, nil
		}
		return ui.New(c, opts)
	})
	f.waitFor(t, "password")
	return c, tm, f
}

func TestDeleteCurrentVersion(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{})
	tm.Send(keyShiftD)
	f.waitFor(t, askDeleteV1)
	f.waitFor(t, "y yes")
	tm.Send(keyY)
	f.waitFor(t, "version 1 is deleted")
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == "deleted version 1"
	})
	f.waitFor(t, "* db")
	if got := c.versionOpCalls(); !slices.Equal(got, []string{"delete secret/app/db@1"}) {
		t.Errorf("version actions = %v", got)
	}
	if got := c.readCalls(); len(got) != 2 {
		t.Errorf("reads = %v; want 2: the open and the read after the delete", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestDeleteVersionNoIsDefault(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{})
	for _, answer := range []tea.KeyPressMsg{keyN, enter, keyQ} {
		tm.Send(keyShiftD)
		f.waitFor(t, askDeleteV1)
		tm.Send(answer)
		f.waitGone(t, askDeleteV1)
		f.waitFor(t, "password")
	}
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
}

func TestDeleteVersionFromHistoryRow(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	down(tm, 2)
	f.waitFor(t, "> version 1")
	tm.Send(keyShiftD)
	f.waitFor(t, askDeleteV1)
	tm.Send(keyY)
	f.waitFor(t, "deleted version 1")
	waitHistories(t, c, 2)
	f.waitFor(t, "> version 1")
	if got := c.versionOpCalls(); !slices.Equal(got, []string{"delete secret/app/db@1"}) {
		t.Errorf("version actions = %v", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

// waitHistories waits until Versions has n calls.
func waitHistories(t *testing.T, c *fakeClient, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(c.historyCalls()) < n {
		time.Sleep(5 * time.Millisecond)
	}
	if got := c.historyCalls(); len(got) < n {
		t.Fatalf("Versions calls = %v; want %d", got, n)
	}
}

func TestUndeleteVersionInVersionView(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	c.readVersion = func(_ context.Context, _, _ string, n int) (bao.Secret, error) {
		return bao.Secret{Version: n, Data: map[string]any{"password": "VAL-PASS-V2"}}, nil //nolint:gosec // G101: test data, not a credential.
	}
	tm.Send(keyJ)
	f.waitFor(t, "> version 2")
	tm.Send(enter)
	f.waitFor(t, "version 2 is deleted")
	tm.Send(keyShiftU)
	f.waitFor(t, "Undelete version 2? y/N")
	tm.Send(keyY)
	f.waitFor(t, "undeleted version 2")
	f.waitFor(t, "the current version is 3")
	f.waitFor(t, masked)
	if got := c.versionOpCalls(); !slices.Equal(got, []string{"undelete secret/app/db@2"}) {
		t.Errorf("version actions = %v", got)
	}
	if got := c.versionReadCalls(); !slices.Equal(got, []string{"secret/app/db@2"}) {
		t.Errorf("ReadVersion calls = %v; want the read after the undelete only", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestVersionActionRefused(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	tm.Send(keyShiftU)
	f.waitFor(t, "version 3 is not deleted")
	tm.Send(keyJ)
	f.waitFor(t, "> version 2")
	tm.Send(keyShiftD)
	f.waitFor(t, "version 2 is already deleted")
	finish(t, tm, keyQ)

	destroyed := bao.Secret{Version: 3, Destroyed: true}
	c2, tm2, f2 := openSecret(t, secrets(map[string]bao.Secret{"app/db": destroyed}))
	f2.waitFor(t, "version 3 is destroyed")
	tm2.Send(keyShiftD)
	f2.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == "version 3 is destroyed"
	})
	tm2.Send(keyShiftU)
	f2.waitFor(t, "version 3 is destroyed")
	finish(t, tm2, keyQ)
	if n := len(c.versionOpCalls()) + len(c2.versionOpCalls()); n != 0 {
		t.Errorf("%d version actions; want none", n)
	}
}

func TestVersionActionsReadOnly(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{ReadOnly: true})
	tm.Send(keyShiftD)
	f.waitFor(t, "read-only")
	tm.Send(keyH)
	f.waitGone(t, "version history")
	tm.Send(keyShiftD)
	f.waitFor(t, "read-only")
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
	if f.anyContains("Delete version") {
		t.Error("a delete question showed with --read-only")
	}
}

func TestVersionActionsNotInEditMode(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{})
	tm.Send(keyE)
	f.waitFor(t, "· edit · 0 staged")
	tm.Send(keyShiftD)
	tm.Send(keyS)
	f.waitUntil(t, "with the note in the help line", func(frame string) bool {
		return lastLine(frame) == "nothing to save"
	})
	if f.anyContains("Delete version") {
		t.Error("D asked to delete the version in edit mode")
	}
	tm.Send(keyEsc)
	f.waitGone(t, "· edit")
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
}

func TestVersionActionDenied(t *testing.T) {
	c, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": dbSecret}), func(c *fakeClient) tea.Model {
		c.deleteVersion = func(context.Context, string, string, int) error {
			return &bao.Error{Kind: bao.Denied, Op: "delete the version", Status: 403}
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "password")
	tm.Send(keyShiftD)
	f.waitFor(t, askDeleteV1)
	tm.Send(keyY)
	f.waitFor(t, "permission denied: this token cannot delete version 1")
	if strings.Contains(f.current(), "* db") {
		t.Error("the tree marks db after a denied delete")
	}
	if got := c.readCalls(); len(got) != 1 {
		t.Errorf("reads = %v; want only the open", got)
	}
	finish(t, tm, keyQ)
}

func TestVersionActionInSummary(t *testing.T) {
	_, tm, f := openActed(t, ui.Options{})
	tm.Send(keyShiftD)
	f.waitFor(t, askDeleteV1)
	tm.Send(keyY)
	f.waitFor(t, "deleted version 1")
	final := finalInner(t, tm, keyQ)
	if s := ui.Summary(final, nil); !strings.Contains(s, "secret/app/db") {
		t.Errorf("Summary = %q; want secret/app/db", s)
	}
}

var keyShiftX = tea.KeyPressMsg{Code: 'X', Text: "X"}

const (
	askDestroyV1 = "Destroy version 1?"
	typeV1       = "Type 1 and press enter to destroy it."
)

func TestDestroyNeedsVersionNumber(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{})
	tm.Send(keyShiftX)
	f.waitFor(t, askDestroyV1)
	f.waitFor(t, "It is permanently destroyed")
	f.waitFor(t, typeV1)
	f.waitFor(t, "enter destroy")
	typeText(tm, "1")
	tm.Send(enter)
	f.waitFor(t, "destroyed version 1")
	if got := c.versionOpCalls(); !slices.Equal(got, []string{"destroy secret/app/db@1"}) {
		t.Errorf("version actions = %v", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestDestroyWrongTextDestroysNothing(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{})
	for _, text := range []string{"y", "12", ""} {
		tm.Send(keyShiftX)
		f.waitFor(t, typeV1)
		typeText(tm, text)
		tm.Send(enter)
		f.waitUntil(t, "with the note in the help line", func(frame string) bool {
			return lastLine(frame) == "nothing destroyed"
		})
		f.waitFor(t, "password")
	}
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
}

func TestDestroyEscCancels(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{})
	tm.Send(keyShiftX)
	f.waitFor(t, typeV1)
	typeText(tm, "1")
	tm.Send(keyEsc)
	f.waitGone(t, typeV1)
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
}

func TestDestroyTypesQ(t *testing.T) {
	_, tm, f := openActed(t, ui.Options{})
	tm.Send(keyShiftX)
	f.waitFor(t, typeV1)
	typeText(tm, "q?")
	f.waitForPlain(t, "> q?")
	tm.Send(keyEsc)
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
}

func TestDestroyFromHistory(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	tm.Send(keyJ)
	f.waitFor(t, "> version 2")
	tm.Send(keyShiftX)
	f.waitFor(t, "Type 2 and press enter to destroy it.")
	typeText(tm, "2")
	tm.Send(enter)
	f.waitFor(t, "destroyed version 2")
	waitHistories(t, c, 2)
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); !slices.Equal(got, []string{"destroy secret/app/db@2"}) {
		t.Errorf("version actions = %v", got)
	}

	destroyed := bao.Secret{Version: 3, Destroyed: true}
	c2, tm2, f2 := openSecret(t, secrets(map[string]bao.Secret{"app/db": destroyed}))
	f2.waitFor(t, "version 3 is destroyed")
	tm2.Send(keyShiftX)
	f2.waitFor(t, "version 3 is already destroyed")
	finish(t, tm2, keyQ)
	if got := c2.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
}

func TestDestroyReadOnly(t *testing.T) {
	c, tm, f := openActed(t, ui.Options{ReadOnly: true})
	tm.Send(keyShiftX)
	f.waitFor(t, "read-only")
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
	if f.anyContains("Destroy version") {
		t.Error("a destroy question showed with --read-only")
	}
}

// TestVersionKeysWithoutRows checks that D, U and X do nothing in a version list without rows:
// while it loads, and after its read failed.
func TestVersionKeysWithoutRows(t *testing.T) {
	hold := make(chan struct{})
	c, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": histCurrent}), func(c *fakeClient) tea.Model {
		c.versions = func(context.Context, string, string) (bao.History, error) {
			<-hold
			return bao.History{}, &bao.Error{Kind: bao.Denied, Op: "read the versions", Status: 403}
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "version 3")
	tm.Send(keyV)
	f.waitFor(t, "version history")
	for _, k := range []tea.KeyPressMsg{keyShiftD, keyShiftU, keyShiftX} {
		tm.Send(k)
	}
	close(hold)
	f.waitFor(t, "permission denied: this token cannot read the")
	for _, k := range []tea.KeyPressMsg{keyShiftD, keyShiftU, keyShiftX} {
		tm.Send(k)
	}
	tm.Send(keyEsc)
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
	if got := c.versionOpCalls(); len(got) != 0 {
		t.Errorf("version actions = %v; want none", got)
	}
}

// TestVersionActionDeniedDeadToken checks that a Denied version action checks the token, and that
// a dead token goes to the login screen.
func TestVersionActionDeniedDeadToken(t *testing.T) {
	var dead atomic.Bool
	c, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": dbSecret}), func(c *fakeClient) tea.Model {
		// The token has an hour left, so that only the check after the Denied action finds it dead.
		c.lookup = func(ctx context.Context, token string) (bao.TokenInfo, error) {
			if dead.Load() {
				return deniedLookup(ctx, token)
			}
			return bao.TokenInfo{DisplayName: "env", TTL: time.Hour}, nil
		}
		c.deleteVersion = func(context.Context, string, string, int) error {
			dead.Store(true)
			return &bao.Error{Kind: bao.Denied, Op: "delete the version", Status: 403}
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "password")
	tm.Send(keyShiftD)
	f.waitFor(t, askDeleteV1)
	tm.Send(keyY)
	f.waitFor(t, "Token:")
	finish(t, tm, ctrlC)
	if got := c.versionOpCalls(); !slices.Equal(got, []string{"delete secret/app/db@1"}) {
		t.Errorf("version actions = %v", got)
	}
}

// openVersionView opens the view of version 1 in the history. After the first version action,
// the list gives version 1 as deleted or destroyed, and each read of version 1 waits until hold is
// closed and then gives after.
func openVersionView(t *testing.T, hold chan struct{}, after func() (bao.Secret, error)) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	c, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": histCurrent}), func(c *fakeClient) tea.Model {
		c.versions = func(context.Context, string, string) (bao.History, error) {
			ops := c.versionOpCalls()
			if len(ops) == 0 {
				return histList, nil
			}
			l := bao.History{Current: 3, Versions: slices.Clone(histList.Versions)}
			l.Versions[2].Deleted = strings.HasPrefix(ops[0], "delete ")
			l.Versions[2].Destroyed = strings.HasPrefix(ops[0], "destroy ")
			return l, nil
		}
		c.readVersion = func(_ context.Context, _, _ string, n int) (bao.Secret, error) {
			if len(c.versionOpCalls()) == 0 {
				return histReadVersion(context.Background(), "", "", n)
			}
			<-hold
			return after()
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "version 3")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	f.waitFor(t, "> version 1")
	tm.Send(enter)
	f.waitFor(t, "token")
	f.waitGone(t, "> version 1")
	return c, tm, f
}

// TestBackDuringRefreshStaysInList checks that back while the view of a version is read again
// after an action stays in the list: the result of the read does not open the view again.
func TestBackDuringRefreshStaysInList(t *testing.T) {
	hold := make(chan struct{})
	c, tm, f := openVersionView(t, hold, func() (bao.Secret, error) { return bao.Secret{Version: 1, Deleted: true}, nil })
	tm.Send(keyShiftD)
	f.waitFor(t, askDeleteV1)
	tm.Send(keyY)
	f.waitFor(t, "loading version 1…")
	tm.Send(keyH)
	f.waitGone(t, "loading version 1…")
	close(hold)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(c.versionReadCalls()) < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if frame := f.current(); !strings.Contains(frame, "> version 1") || !strings.Contains(frame, "deleted") {
		t.Errorf("the list with version 1 deleted does not show after back; last frame:\n%s", frame)
	}
	finish(t, tm, keyQ)
}

// TestActionClosesStaleVersionView checks that the view of a version closes while it is read
// again after an action, so that its old values and flags are not used, and that a failed read
// leaves the list with its error.
func TestActionClosesStaleVersionView(t *testing.T) {
	hold := make(chan struct{})
	_, tm, f := openVersionView(t, hold, func() (bao.Secret, error) {
		return bao.Secret{}, &bao.Error{Kind: bao.Other, Op: "read the secret", Status: 500}
	})
	tm.Send(keyShiftX)
	f.waitFor(t, "Type 1 and press enter to destroy it.")
	typeText(tm, "1")
	tm.Send(enter)
	f.waitFor(t, "loading version 1…")
	f.waitFor(t, "> version 1")
	close(hold)
	f.waitFor(t, "cannot read version 1")
	tm.Send(keyShiftX)
	f.waitFor(t, "version 1 is already destroyed")
	finish(t, tm, keyQ)
	noValue(t, f)
}
