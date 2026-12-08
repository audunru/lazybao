package ui

import (
	"testing"

	"github.com/audunru/lazybao/internal/bao"
)

func TestPositionCountsNodes(t *testing.T) {
	a, b := &node{}, &node{}
	rows := []row{{n: a}, {text: "no secrets"}, {n: b}}
	for _, tt := range []struct{ cursor, i, n int }{{0, 1, 2}, {1, 1, 2}, {2, 2, 2}} {
		if i, n := position(rows, tt.cursor); i != tt.i || n != tt.n {
			t.Errorf("cursor %d: %d/%d; want %d/%d", tt.cursor, i, n, tt.i, tt.n)
		}
	}
	if _, n := position([]row{{text: "loading…"}}, 0); n != 0 {
		t.Errorf("only a message row: n = %d; want 0", n)
	}
	if _, n := position(nil, 0); n != 0 {
		t.Errorf("no rows: n = %d; want 0", n)
	}
}

func TestReloginUnloadsLoading(t *testing.T) {
	tr := newTree([]string{"secret"})
	m := tr.mounts[0]
	m.state = loaded
	app := m.add("app/", true)
	app.state = loading
	b, _ := browse{tree: tr, focus: keysFocus}.relogin(2)
	if app.state != notLoaded || m.state != loaded {
		t.Error("relogin did not set the loading folder to not loaded, or changed a loaded mount")
	}
	if b.gen != 2 {
		t.Errorf("gen %d; want 2", b.gen)
	}
}

func TestCheckRead404KeepsTypedPath(t *testing.T) {
	tr := newTree([]string{"secret"})
	tr.ensure("secret", "nope")
	b := browse{tree: tr, focus: keysFocus, sec: newSecretView("secret", "nope")}
	b, _ = b.update(readMsg{check: true, err: &bao.Error{Kind: bao.Other, Op: "read the secret", Status: 404}})
	if b.tree.find("secret", "nope") == nil {
		t.Error("the check read removed the typed path")
	}
}

func TestDropTypedKeepsFolderListedBeforeRelogin(t *testing.T) {
	tr := newTree([]string{"secret"})
	team := tr.ensure("secret", "team/")
	b := browse{tree: tr}
	team.state = loading
	_ = b.list(team) // the LIST of team/ runs
	b, _ = b.relogin(2)
	typo := b.tree.ensure("secret", "team/typo")
	b.tree.dropTyped(typo)
	if b.tree.find("secret", "team/") == nil {
		t.Error("team/ is gone; the user opened it, so it can exist")
	}
}

func TestPanelWidths(t *testing.T) {
	for _, tt := range []struct{ width, left int }{{40, 24}, {80, 32}, {120, 48}} {
		left, right := panelWidths(tt.width)
		if left+right != tt.width || left < 24 || right < 4 || left != tt.left {
			t.Errorf("width %d: left %d, right %d; want left %d, right %d", tt.width, left, right, tt.left, tt.width-tt.left)
		}
	}
}
