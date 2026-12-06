package ui

import "testing"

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
