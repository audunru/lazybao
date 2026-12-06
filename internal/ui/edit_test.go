package ui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

var keyE = tea.KeyPressMsg{Code: 'e', Text: "e"}

const readOnlyNote = "read-only: lazybao was started with --read-only"

func TestEditModeHead(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	f.waitFor(t, "e edit")
	tm.Send(keyE)
	f.waitFor(t, "version 1 · edit · 0 staged")
	f.waitFor(t, "enter edit")
	finish(t, tm, keyQ)
	noValue(t, f)
}

func TestEditReadOnly(t *testing.T) {
	_, tm, f := openSecretWith(t, secrets(map[string]bao.Secret{"app/db": dbSecret}), func(c *fakeClient) tea.Model {
		return ui.New(c, ui.Options{Mounts: []string{"secret"}, ReadOnly: true})
	})
	f.waitFor(t, "password")
	f.waitFor(t, "y copy")
	if strings.Contains(lastLine(f.current()), "e edit") {
		t.Error("the help line shows e edit with --read-only")
	}
	tm.Send(keyE)
	f.waitFor(t, readOnlyNote)
	finish(t, tm, keyQ)
	if f.anyContains("· edit") {
		t.Error("edit mode started with --read-only")
	}
}

func TestEditDeletedSecret(t *testing.T) {
	for name, s := range map[string]bao.Secret{
		"deleted":   {Version: 2, Deleted: true},
		"destroyed": {Version: 2, Deleted: true, Destroyed: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": s}))
			f.waitFor(t, "version 2 is "+name)
			tm.Send(keyE)
			f.waitUntil(t, "with the note in the help line", func(frame string) bool {
				return lastLine(frame) == "version 2 is "+name
			})
			finish(t, tm, keyQ)
			if f.anyContains("· edit") {
				t.Error("edit mode started on a " + name + " version")
			}
		})
	}
}

func TestEditNoKeys(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": {Version: 1}}))
	f.waitFor(t, "no keys")
	tm.Send(keyE)
	f.waitFor(t, "no keys to edit")
	finish(t, tm, keyQ)
	if f.anyContains("· edit") {
		t.Error("edit mode started on a secret without keys")
	}
}

func TestEditEscWithoutChangesLeaves(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(keyEsc)
	f.waitGone(t, "· edit")
	f.waitFor(t, "version 1")
	f.waitFor(t, "password")
	finish(t, tm, keyQ)
}

func TestEditValuesMasked(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	f.waitCount(t, masked, 2)
	finish(t, tm, keyQ)
	noValue(t, f)
}
