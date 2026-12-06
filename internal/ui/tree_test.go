package ui

import (
	"slices"
	"strconv"
	"testing"
)

// shown gives each row as "depth:label", so that a test compares rows in one line.
func shown(rows []row) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		text := r.text
		if r.n != nil {
			text = r.n.label()
		}
		out = append(out, strconv.Itoa(r.depth)+":"+text)
	}
	return out
}

func TestRowsOpenClosed(t *testing.T) {
	tr := newTree([]string{"secret", "team/kv"})
	s := tr.find("secret", "")
	s.open = true
	tr.merge(s, []string{"b/", "a"})

	want := []string{"0:secret/", "1:a", "1:b/", "0:team/kv/"}
	if got := shown(tr.rows("")); !slices.Equal(got, want) {
		t.Errorf("open rows = %q; want %q", got, want)
	}

	s.open = false
	want = []string{"0:secret/", "0:team/kv/"}
	if got := shown(tr.rows("")); !slices.Equal(got, want) {
		t.Errorf("closed rows = %q; want %q", got, want)
	}
}

func TestRowsMessages(t *testing.T) {
	cases := []struct {
		name  string
		setup func(tr *tree, s *node)
		want  []string
	}{
		{"empty", func(tr *tree, s *node) { tr.merge(s, nil) }, []string{"0:secret/", "1:no secrets"}},
		{"loading", func(_ *tree, s *node) { s.state = loading }, []string{"0:secret/", "1:loading…"}},
		{"failed with children", func(tr *tree, s *node) {
			tr.ensure("secret", "x/")
			s.state, s.errText = failed, "permission denied"
		}, []string{"0:secret/", "1:permission denied", "1:x/"}},
		{"empty with children from g", func(tr *tree, s *node) {
			tr.merge(s, nil)
			tr.ensure("secret", "y")
		}, []string{"0:secret/", "1:y"}},
	}
	for _, c := range cases {
		tr := newTree([]string{"secret"})
		s := tr.find("secret", "")
		s.open = true
		c.setup(tr, s)
		if got := shown(tr.rows("")); !slices.Equal(got, c.want) {
			t.Errorf("%s: rows = %q; want %q", c.name, got, c.want)
		}
	}
}

func TestMergeKeepsKnownChildren(t *testing.T) {
	tr := newTree([]string{"secret"})
	app := tr.ensure("secret", "x/app/")
	x := tr.find("secret", "x/")
	x.state, x.errText = failed, "permission denied · press g to open a path"
	s := tr.find("secret", "")

	tr.merge(s, []string{"x/", "y"})

	if got := tr.find("secret", "x/"); got != x {
		t.Fatalf("x/ is a new node after merge")
	}
	if got := tr.find("secret", "x/app/"); got != app {
		t.Errorf("x/app/ is lost after merge")
	}
	if x.state != failed || x.errText == "" {
		t.Errorf("x/ state = %v %q; want it unchanged", x.state, x.errText)
	}
	y := tr.find("secret", "y")
	if y == nil || y.kind != secretKind || y.parent != s {
		t.Errorf("y = %+v; want a secret under secret/", y)
	}
	if s.state != loaded || s.empty {
		t.Errorf("secret/ state = %v, empty = %v; want loaded, not empty", s.state, s.empty)
	}
}

func TestMergeOverlap(t *testing.T) {
	tr := newTree([]string{"secret"})
	s := tr.find("secret", "")
	b := tr.ensure("secret", "b/")
	tr.ensure("secret", "d")
	tr.merge(s, []string{"e", "b/", "a", "d", "c/", "a"})

	var names []string
	for _, c := range s.children {
		names = append(names, c.name)
	}
	if want := []string{"a", "b/", "c/", "d", "e"}; !slices.Equal(names, want) {
		t.Errorf("children = %q; want %q", names, want)
	}
	if tr.find("secret", "b/") != b {
		t.Errorf("b/ is a new node after merge")
	}
}

func TestEnsureSecret(t *testing.T) {
	tr := newTree([]string{"secret"})
	db := tr.ensure("secret", "a/b/db")
	if db == nil || db.kind != secretKind || db.name != "db" || db.path != "a/b/db" || db.mount != "secret" {
		t.Fatalf("db = %+v; want secret a/b/db", db)
	}
	for _, p := range []string{"a/", "a/b/"} {
		f := tr.find("secret", p)
		if f == nil || f.kind != folderKind || !f.open || f.state != notLoaded {
			t.Errorf("%s = %+v; want an open folder that is not loaded", p, f)
		}
	}
	if db.parent != tr.find("secret", "a/b/") {
		t.Errorf("db.parent is not a/b/")
	}
	if again := tr.ensure("secret", "a/b/db"); again != db {
		t.Errorf("second ensure gives a new node")
	}
	if m := tr.ensure("secret", ""); m != tr.mounts[0] {
		t.Errorf("ensure of the mount root = %+v; want the mount node", m)
	}
	if f := tr.ensure("secret", "a/c/"); f == nil || f.kind != folderKind || !f.open {
		t.Errorf("ensure of a folder = %+v; want an open folder", f)
	}
	if n := tr.ensure("nope", "a"); n != nil {
		t.Errorf("ensure on an unknown mount = %+v; want nil", n)
	}
}

func TestSplitPath(t *testing.T) {
	tr := newTree([]string{"secret", "team", "team/kv"})
	cases := []struct {
		full, mount, path string
		ok                bool
	}{
		{"team/kv/a/", "team/kv", "a/", true},
		{"team/x", "team", "x", true},
		{"secret", "secret", "", true},
		{"secret/", "secret", "", true},
		{"secret/a/b", "secret", "a/b", true},
		{"nope/a", "", "", false},
		{"", "", "", false},
		{"secretx/a", "", "", false},
		{"secret/a//b", "", "", false},
		{"secret/../a", "", "", false},
		{"secret/./a", "", "", false},
		{"secret/a/..", "", "", false},
		{"/secret/a", "secret", "a", true},
		{"secret//", "secret", "", true},
		{"secret///", "secret", "", true},
		{"//", "", "", false},
		{"/", "", "", false},
	}
	for _, c := range cases {
		mount, path, ok := tr.splitPath(c.full)
		if mount != c.mount || path != c.path || ok != c.ok {
			t.Errorf("splitPath(%q) = %q, %q, %v; want %q, %q, %v", c.full, mount, path, ok, c.mount, c.path, c.ok)
		}
	}
}

func TestRowsFilter(t *testing.T) {
	tr := newTree([]string{"secret"})
	s := tr.find("secret", "")
	s.open = true
	tr.merge(s, []string{"app/"})
	app := tr.find("secret", "app/")
	app.open = true
	tr.merge(app, []string{"db", "types"})
	closed := tr.ensure("secret", "other/db")
	closed.parent.open = false

	cases := []struct {
		filter string
		want   []string
	}{
		{"DB", []string{"0:secret/", "1:app/", "2:db"}},
		{"zzz", []string{}},
		{"", []string{"0:secret/", "1:app/", "2:db", "2:types", "1:other/"}},
	}
	for _, c := range cases {
		if got := shown(tr.rows(c.filter)); !slices.Equal(got, c.want) {
			t.Errorf("rows(%q) = %q; want %q", c.filter, got, c.want)
		}
	}

	// Message rows are hidden while a filter is set.
	app.state = failed
	app.errText = "db is denied"
	if got := shown(tr.rows("db")); !slices.Equal(got, []string{"0:secret/", "1:app/", "2:db"}) {
		t.Errorf("rows with a failed node = %q; want no message row", got)
	}
}

func TestMergeRemovesUnlisted(t *testing.T) {
	tr := newTree([]string{"secret"})
	tr.ensure("secret", "ap")
	tr.ensure("secret", "app")
	tr.ensure("secret", "gone/db")
	s := tr.find("secret", "")
	s.open = true

	tr.merge(s, []string{"app/"})

	if got := shown(tr.rows("")); !slices.Equal(got, []string{"0:secret/", "1:app/"}) {
		t.Errorf("rows = %q; want only the listed folder app/", got)
	}
	if tr.find("secret", "gone/db") != nil {
		t.Errorf("gone/db is still in the tree")
	}
}

func TestEnsureMarksTyped(t *testing.T) {
	tr := newTree([]string{"secret"})
	db := tr.ensure("secret", "x/app/db")
	for _, p := range []string{"x/", "x/app/", "x/app/db"} {
		if n := tr.find("secret", p); n == nil || !n.typed {
			t.Errorf("%s: not typed", p)
		}
	}
	if tr.find("secret", "").typed {
		t.Error("the mount is typed")
	}
	db.typed = false
	if tr.ensure("secret", "x/app/db"); db.typed {
		t.Error("ensure marked a node that it did not add")
	}
}

func TestMergeClearsTyped(t *testing.T) {
	tr := newTree([]string{"secret"})
	db := tr.ensure("secret", "app/db")
	tr.merge(tr.find("secret", ""), []string{"app/"})
	if tr.find("secret", "app/").typed {
		t.Error("app/ is typed after a LIST returned it")
	}
	if !db.typed {
		t.Error("db is not typed; no LIST returned it")
	}
}

func TestDropTyped(t *testing.T) {
	tr := newTree([]string{"secret"})
	nope := tr.ensure("secret", "x/app/nope")
	tr.dropTyped(nope)
	if tr.find("secret", "x/") != nil {
		t.Error("x/ is still in the tree")
	}
	if c := tr.find("secret", "").children; len(c) != 0 {
		t.Errorf("mount children = %d; want 0", len(c))
	}
}

func TestDropTypedKeepsParentWithChildren(t *testing.T) {
	tr := newTree([]string{"secret"})
	a := tr.ensure("secret", "x/a")
	tr.ensure("secret", "x/b")
	tr.dropTyped(a)
	if tr.find("secret", "x/a") != nil {
		t.Error("x/a is still in the tree")
	}
	if tr.find("secret", "x/") == nil || tr.find("secret", "x/b") == nil {
		t.Error("x/ or x/b is gone")
	}
}

func TestDropTypedKeepsListed(t *testing.T) {
	tr := newTree([]string{"secret"})
	tr.merge(tr.find("secret", ""), []string{"app/"})
	app := tr.find("secret", "app/")
	tr.merge(app, []string{"db"})
	tr.dropTyped(tr.find("secret", "app/db"))
	if tr.find("secret", "app/db") == nil {
		t.Error("a listed secret was removed")
	}
	tr.dropTyped(nil)
}

func TestDropTypedKeepsFolderWithList(t *testing.T) {
	tr := newTree([]string{"secret"})
	team := tr.ensure("secret", "team/")
	team.state, team.errText = failed, "permission denied"
	typo := tr.ensure("secret", "team/typo")
	tr.dropTyped(typo)
	if tr.find("secret", "team/typo") != nil {
		t.Error("team/typo is still in the tree")
	}
	if tr.find("secret", "team/") == nil {
		t.Error("team/ is gone; a LIST ran for it, so it can exist")
	}
}
