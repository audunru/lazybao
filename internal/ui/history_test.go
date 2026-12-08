package ui_test

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

var keyV = tea.KeyPressMsg{Code: 'v', Text: "v"}

// The secret of the history tests: version 3 is current and read; version 2 is deleted; version 1
// has other keys.
var (
	histCurrent = bao.Secret{Version: 3, Data: map[string]any{"password": "VAL-PASS-3", "username": "VAL-USER-1"}}
	histOld     = bao.Secret{Version: 1, Data: map[string]any{"password": "VAL-PASS-OLD", "token": "VAL-TOKEN-OLD"}} //nolint:gosec // G101: test data, not a credential.
	histTimes   = []time.Time{
		time.Date(2026, 12, 7, 15, 4, 0, 0, time.UTC),
		time.Date(2026, 12, 6, 9, 30, 0, 0, time.UTC),
		time.Date(2026, 12, 5, 14, 27, 0, 0, time.UTC),
	}
	histList = bao.History{Current: 3, Versions: []bao.Version{
		{Number: 3, Created: histTimes[0]},
		{Number: 2, Created: histTimes[1], Deleted: true},
		{Number: 1, Created: histTimes[2]},
	}}
)

// created is the created time of a version as the list shows it.
func created(t time.Time) string { return t.Local().Format("Jan 02, 2006 03:04 PM") }

// histVersions gives the version list of the history tests.
func histVersions(context.Context, string, string) (bao.History, error) { return histList, nil }

// histReadVersion gives version 1 of the history tests.
func histReadVersion(_ context.Context, _, _ string, n int) (bao.Secret, error) {
	if n == 1 {
		return histOld, nil
	}
	return bao.Secret{}, &bao.Error{Kind: bao.Other, Op: "read the secret", Status: 500}
}

// openHistory opens db with current as its current version, with the version list and the
// version reads of the history tests, and presses v.
func openHistory(t *testing.T, current bao.Secret, opts ui.Options) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	opts.Mounts = []string{"secret"}
	c, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": current}), func(c *fakeClient) tea.Model {
		c.versions, c.readVersion = histVersions, histReadVersion
		return ui.New(c, opts)
	})
	f.waitFor(t, "version "+strconv.Itoa(current.Version))
	tm.Send(keyV)
	f.waitFor(t, "version history")
	f.waitFor(t, "> version 3")
	return c, tm, f
}

// down moves the cursor down n rows.
func down(tm *teatest.TestModel, n int) {
	for range n {
		tm.Send(keyJ)
	}
}

func TestHistoryList(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	frame := f.current()
	for _, want := range []string{
		"> version 3  current  " + created(histTimes[0]),
		"  version 2  deleted  " + created(histTimes[1]),
		"  version 1           " + created(histTimes[2]),
	} {
		if !strings.Contains(frame, want) {
			t.Errorf("the list has no row %q:\n%s", want, frame)
		}
	}
	if i, j := strings.Index(frame, "version 3 "), strings.Index(frame, "version 1 "); i > j {
		t.Error("the list is not newest first")
	}
	if !strings.Contains(lastLine(frame), "enter view") {
		t.Errorf("help line = %q", lastLine(frame))
	}
	if got := c.historyCalls(); !slices.Equal(got, []string{"secret/app/db"}) {
		t.Errorf("Versions calls = %v", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestHistoryViewOldVersionMasked(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	down(tm, 2)
	f.waitFor(t, "> version 1")
	tm.Send(enter)
	f.waitFor(t, "the current version is 3")
	f.waitCount(t, masked, 2)
	if got := c.versionReadCalls(); !slices.Equal(got, []string{"secret/app/db@1"}) {
		t.Errorf("ReadVersion calls = %v", got)
	}
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "VAL-TOKEN-OLD")
	if strings.Contains(f.current(), "VAL-PASS-OLD") {
		t.Error("the password value of version 1 shows; only token was shown")
	}
	tm.Send(keyH)
	f.waitFor(t, "> version 1")
	if strings.Contains(f.current(), "VAL-") {
		t.Error("a value shows in the list")
	}
	tm.Send(keyEsc)
	f.waitFor(t, "username")
	if strings.Contains(f.current(), "version history") {
		t.Error("esc did not close the history")
	}
	finish(t, tm, keyQ)
}

func TestHistoryViewReadVersionNoRequest(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	tm.Send(enter)
	f.waitFor(t, "the current version is 3")
	f.waitFor(t, "username")
	tm.Send(keyH)
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "version 2 is deleted")
	if got := c.versionReadCalls(); len(got) != 0 {
		t.Errorf("ReadVersion calls = %v; want none", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestHistoryReadVersionError(t *testing.T) {
	_, tm, f := openHistory(t, bao.Secret{Version: 4, Data: map[string]any{"k": "VAL-K"}}, ui.Options{})
	// Version 3 is not the version that was read (4), so enter reads it, and the fake fails.
	tm.Send(enter)
	f.waitFor(t, "cannot read version 3: the request failed")
	f.waitFor(t, "> version 3")
	tm.Send(keyJ)
	f.waitGone(t, "cannot read version 3")
	finish(t, tm, keyQ)
}

func TestHistoryListDenied(t *testing.T) {
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": histCurrent}), func(c *fakeClient) tea.Model {
		c.versions = func(context.Context, string, string) (bao.History, error) {
			return bao.History{}, &bao.Error{Kind: bao.Denied, Op: "read the versions", Status: 403}
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "version 3")
	tm.Send(keyV)
	f.waitFor(t, "permission denied: this token cannot read the")
	finish(t, tm, keyQ)
}

func TestHistoryFromDeletedCurrent(t *testing.T) {
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": {Version: 3, Deleted: true}}),
		func(c *fakeClient) tea.Model {
			c.versions, c.readVersion = histVersions, histReadVersion
			return ui.New(c, ui.Options{Mounts: []string{"secret"}})
		})
	f.waitFor(t, "version 3 is deleted")
	f.waitFor(t, "v versions")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	finish(t, tm, keyQ)
}

// A list result of an earlier opening of the history is dropped.
func TestHistoryLateListDropped(t *testing.T) {
	first := make(chan struct{})
	var calls int
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": histCurrent}), func(c *fakeClient) tea.Model {
		c.versions = func(context.Context, string, string) (bao.History, error) {
			c.mu.Lock()
			calls++
			n := calls
			c.mu.Unlock()
			if n == 1 {
				<-first
				return bao.History{Current: 9, Versions: []bao.Version{{Number: 9, Created: histTimes[0]}}}, nil
			}
			return histList, nil
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "version 3")
	tm.Send(keyV)
	f.waitFor(t, "loading…")
	tm.Send(keyH)
	f.waitGone(t, "version history")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	close(first)
	time.Sleep(50 * time.Millisecond)
	if strings.Contains(f.current(), "version 9") {
		t.Error("the late result of the first list shows")
	}
	finish(t, tm, keyQ)
}

func TestHistoryHideAfterIdle(t *testing.T) {
	clk := ui.NewFakeClock()
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": histCurrent}), func(c *fakeClient) tea.Model {
		c.versions, c.readVersion = histVersions, histReadVersion
		return ui.NewWithClock(c, ui.Options{Mounts: []string{"secret"}, HideAfter: 30 * time.Second}, clk)
	})
	f.waitFor(t, "version 3")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	tm.Send(enter)
	f.waitFor(t, "the current version is 3")
	tm.Send(enter)
	f.waitFor(t, "VAL-PASS-OLD")
	clk.Advance(31 * time.Second)
	f.waitGone(t, "VAL-PASS-OLD")
	finish(t, tm, keyQ)
}

// openDiff opens db with read as its current version and old as version 1, opens the history and
// the diff of version 1.
func openDiff(t *testing.T, read, old bao.Secret) (*teatest.TestModel, *frames) {
	t.Helper()
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": read}), func(c *fakeClient) tea.Model {
		c.versions = histVersions
		c.readVersion = func(context.Context, string, string, int) (bao.Secret, error) { return old, nil }
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
	f.waitFor(t, "version "+strconv.Itoa(read.Version))
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	f.waitFor(t, "> version 1")
	tm.Send(keyD)
	f.waitFor(t, "version 1 → version "+strconv.Itoa(read.Version))
	return tm, f
}

// The diff shows no value until the user shows one key, and then only the values of that key.
func TestHistoryDiffMasked(t *testing.T) {
	read := bao.Secret{Version: 3, Data: map[string]any{
		"changed": "VAL-NEW-C", "added": "VAL-ADDED", "same": "VAL-SAME", "multi": "VAL-M1\nVAL-M2",
	}}
	old := bao.Secret{Version: 1, Data: map[string]any{
		"changed": "VAL-OLD-C", "removed": "VAL-REMOVED", "same": "VAL-SAME", "multi": "VAL-M1",
	}}
	tm, f := openDiff(t, read, old)
	f.waitFor(t, "version 1 → version 3 · 4 changed")
	for _, row := range []string{"> + added", "  ~ changed", "  ~ multi", "  - removed"} {
		f.waitFor(t, row)
	}
	if strings.Contains(f.current(), "same") {
		t.Error("the diff lists a key that did not change")
	}
	noValue(t, f)
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "version 1: VAL-OLD-C")
	f.waitFor(t, "version 3: VAL-NEW-C")
	for _, v := range []string{"VAL-ADDED", "VAL-REMOVED", "VAL-SAME", "VAL-M"} {
		if strings.Contains(f.current(), v) {
			t.Errorf("the diff shows a value of a key that was not shown")
		}
	}
	tm.Send(enter)
	f.waitGone(t, "VAL-")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "version 1: VAL-M1")
	f.waitFor(t, "VAL-M2")
	if strings.Contains(f.current(), "version 3: VAL") {
		t.Error("a value with more lines is not on the lines under its label")
	}
	tm.Send(enter)
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "version 1: VAL-REMOVED")
	if strings.Contains(f.current(), "version 3: ") {
		t.Error("a removed key shows a value of version 3")
	}
	tm.Send(keyH)
	f.waitFor(t, "> version 1")
	if strings.Contains(f.current(), "VAL-") {
		t.Error("a value shows after the diff closed")
	}
	finish(t, tm, keyQ)
}

func TestHistoryDiffNoDifferences(t *testing.T) {
	data := map[string]any{"k": "VAL-K"}
	tm, f := openDiff(t, bao.Secret{Version: 3, Data: data}, bao.Secret{Version: 1, Data: data})
	f.waitFor(t, "version 1 → version 3 · 0 changed")
	f.waitFor(t, "no differences")
	finish(t, tm, keyQ)
	noValue(t, f)
}

// d in the view of a version opens its diff without a new read, and h goes back to the view.
func TestHistoryDiffFromVersionView(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	down(tm, 2)
	tm.Send(enter)
	f.waitFor(t, "the current version is 3")
	tm.Send(keyD)
	f.waitFor(t, "version 1 → version 3 · 3 changed")
	tm.Send(keyH)
	f.waitFor(t, "the current version is 3")
	if got := c.versionReadCalls(); len(got) != 1 {
		t.Errorf("ReadVersion calls = %v; want 1", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestHistoryDiffRefused(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	tm.Send(keyD)
	f.waitFor(t, "no diff: version 3 is the version that you read")
	tm.Send(keyJ)
	tm.Send(keyD)
	f.waitFor(t, "no diff: version 2 is deleted")
	if got := c.versionReadCalls(); len(got) != 0 {
		t.Errorf("ReadVersion calls = %v; want none", got)
	}
	finish(t, tm, keyQ)
}

func TestHistoryDiffDeletedCurrent(t *testing.T) {
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": {Version: 3, Deleted: true}}),
		func(c *fakeClient) tea.Model {
			c.versions, c.readVersion = histVersions, histReadVersion
			return ui.New(c, ui.Options{Mounts: []string{"secret"}})
		})
	f.waitFor(t, "version 3 is deleted")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	tm.Send(keyD)
	f.waitFor(t, "no diff: version 3 is deleted")
	finish(t, tm, keyQ)
}

// e on version 1 starts edit mode with its data, against the version that was read: s and y write
// that data with cas 3.
func TestHistoryNewVersionFrom(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	down(tm, 2)
	tm.Send(keyE)
	f.waitFor(t, "version 3 · edit · 3 staged")
	for _, row := range []string{"> ~ password", "  + token", "  - username"} {
		f.waitFor(t, row)
	}
	if strings.Contains(f.current(), "version history") {
		t.Error("the history is still open in edit mode")
	}
	tm.Send(keyS)
	f.waitFor(t, "Save version 4?")
	for _, row := range []string{"changed  password", "added    token", "deleted  username"} {
		f.waitFor(t, row)
	}
	tm.Send(keyY)
	f.waitFor(t, "saved version 4")
	w := c.writeCalls()
	if len(w) != 1 || w[0].CAS != 3 || !reflect.DeepEqual(w[0].Data, histOld.Data) {
		t.Errorf("%d writes; want 1 with the data of version 1 and cas 3", len(w))
	}
	if got := c.versionReadCalls(); !slices.Equal(got, []string{"secret/app/db@1"}) {
		t.Errorf("ReadVersion calls = %v", got)
	}
	finish(t, tm, keyQ)
	noValue(t, f)
}

// e in the view of a version needs no new read.
func TestHistoryNewVersionFromView(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	down(tm, 2)
	tm.Send(enter)
	f.waitFor(t, "the current version is 3")
	f.waitFor(t, "e new version")
	tm.Send(keyE)
	f.waitFor(t, "version 3 · edit · 3 staged")
	if got := c.versionReadCalls(); len(got) != 1 {
		t.Errorf("ReadVersion calls = %v; want 1", got)
	}
	// esc with changes asks, as in edit mode.
	tm.Send(keyEsc)
	f.waitFor(t, "Discard the staged changes? y/N")
	tm.Send(keyY)
	f.waitFor(t, "username")
	f.waitGone(t, "· edit")
	finish(t, tm, keyQ)
}

func TestHistoryNewVersionFromReadOnly(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{ReadOnly: true})
	if strings.Contains(lastLine(f.current()), "new version") {
		t.Error("the help shows e with --read-only")
	}
	down(tm, 2)
	tm.Send(keyE)
	f.waitFor(t, "read-only: lazybao was started with --read-only")
	tm.Send(enter)
	f.waitFor(t, "the current version is 3")
	tm.Send(keyE)
	f.waitFor(t, "read-only: lazybao was started with --read-only")
	if strings.Contains(f.current(), "· edit") {
		t.Error("e started edit mode with --read-only")
	}
	if got := c.versionReadCalls(); len(got) != 1 {
		t.Errorf("ReadVersion calls = %v; want 1 (the view)", got)
	}
	finish(t, tm, keyQ)
	if len(c.writeCalls()) != 0 {
		t.Error("a write ran with --read-only")
	}
}

func TestHistoryNewVersionFromDeleted(t *testing.T) {
	c, tm, f := openHistory(t, histCurrent, ui.Options{})
	tm.Send(keyJ)
	tm.Send(keyE)
	f.waitFor(t, "version 2 is deleted")
	if strings.Contains(f.current(), "· edit") {
		t.Error("e on a deleted version started edit mode")
	}
	if got := c.versionReadCalls(); len(got) != 0 {
		t.Errorf("ReadVersion calls = %v; want none", got)
	}
	finish(t, tm, keyQ)
}

// A new version from an old one when the current version is deleted: the keys show, the save
// uses cas 3, and the saved version shows its keys.
func TestHistoryNewVersionFromDeletedCurrent(t *testing.T) {
	var c *fakeClient
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": {Version: 3, Deleted: true}}),
		func(fc *fakeClient) tea.Model {
			c = fc
			fc.versions, fc.readVersion = histVersions, histReadVersion
			return ui.New(fc, ui.Options{Mounts: []string{"secret"}})
		})
	f.waitFor(t, "version 3 is deleted")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	tm.Send(keyE)
	f.waitFor(t, "version 3 · edit · 2 staged")
	f.waitFor(t, "> + password")
	tm.Send(keyS)
	f.waitFor(t, "Save version 4?")
	tm.Send(keyY)
	f.waitFor(t, "saved version 4")
	f.waitFor(t, "> password")
	if w := c.writeCalls(); len(w) != 1 || w[0].CAS != 3 {
		t.Errorf("%d writes; want 1 with cas 3", len(w))
	}
	finish(t, tm, keyQ)
}

// openStale opens db with version 2 as the read version, while the list says that version 3 is
// current. Version 3 has one more key.
func openStale(t *testing.T) (*fakeClient, *teatest.TestModel, *frames) {
	t.Helper()
	read := bao.Secret{Version: 2, Data: map[string]any{"a": "VAL-A"}}
	list := bao.History{Current: 3, Versions: []bao.Version{
		{Number: 3, Created: histTimes[0]}, {Number: 2, Created: histTimes[1]}, {Number: 1, Created: histTimes[2]},
	}}
	return openSecretWith(t, secrets(map[string]bao.Secret{"app/db": read}), func(c *fakeClient) tea.Model {
		c.versions = func(context.Context, string, string) (bao.History, error) { return list, nil }
		c.readVersion = func(_ context.Context, _, _ string, n int) (bao.Secret, error) {
			return bao.Secret{Version: n, Data: map[string]any{"a": "VAL-A", "b": "VAL-B"}}, nil
		}
		return ui.New(c, ui.Options{Mounts: []string{"secret"}})
	})
}

// A diff of a version that is newer than the read one runs from old to new.
func TestHistoryDiffNewerVersion(t *testing.T) {
	_, tm, f := openStale(t)
	f.waitFor(t, "version 2")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	tm.Send(keyD)
	f.waitFor(t, "version 2 → version 3 · 1 changed")
	f.waitFor(t, "> + b")
	finish(t, tm, keyQ)
	noValue(t, f)
}

// e is refused when the list shows a version newer than the read one: the save would be refused.
func TestHistoryNewVersionFromStale(t *testing.T) {
	c, tm, f := openStale(t)
	f.waitFor(t, "version 2")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	tm.Send(keyE)
	f.waitFor(t, "version 3 is current now; open the secret again first")
	if strings.Contains(f.current(), "· edit") {
		t.Error("e started edit mode on a stale read")
	}
	finish(t, tm, keyQ)
	if len(c.writeCalls()) != 0 {
		t.Error("a write ran")
	}
}

// An old version with no keys restores a deleted secret: s asks twice, and y writes it.
func TestHistoryRestoreEmptyVersion(t *testing.T) {
	var c *fakeClient
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": {Version: 3, Deleted: true}}),
		func(fc *fakeClient) tea.Model {
			c = fc
			fc.versions = histVersions
			fc.readVersion = func(context.Context, string, string, int) (bao.Secret, error) {
				return bao.Secret{Version: 1, Data: map[string]any{}}, nil
			}
			return ui.New(fc, ui.Options{Mounts: []string{"secret"}})
		})
	f.waitFor(t, "version 3 is deleted")
	tm.Send(keyV)
	f.waitFor(t, "> version 3")
	down(tm, 2)
	tm.Send(keyE)
	f.waitFor(t, "version 3 · edit · 0 staged")
	tm.Send(keyS)
	f.waitFor(t, "Save version 4?")
	tm.Send(keyY)
	f.waitFor(t, "Version 4 will have no keys. Save it? y/N")
	tm.Send(keyY)
	f.waitFor(t, "saved version 4")
	if w := c.writeCalls(); len(w) != 1 || w[0].CAS != 3 || len(w[0].Data) != 0 {
		t.Errorf("%d writes; want 1 with no keys and cas 3", len(w))
	}
	finish(t, tm, keyQ)
}
