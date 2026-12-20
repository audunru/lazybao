package ui

import (
	"cmp"
	"slices"
	"strings"
)

// kind is what a tree node is.
type kind int

const (
	mountKind kind = iota
	folderKind
	secretKind
)

// loadState is the LIST state of a mount or a folder.
type loadState int

const (
	notLoaded loadState = iota
	loading
	loaded
	failed
)

// node is a mount, a folder or a secret in the tree. Names are raw from the server; they are
// cleaned when shown.
type node struct {
	name     string // "secret", "app/", "db"
	kind     kind
	mount    string // mount of the node
	path     string // path inside the mount: "" for a mount, "a/b/" for a folder, "a/db" for a secret
	parent   *node
	children []*node // sorted by name
	open     bool
	state    loadState
	errText  string // shown when state == failed
	empty    bool   // loaded with no keys from the server
	typed    bool   // added by g (ensure); no LIST of its parent returned it, and no LIST of it ran
	lists    int    // the number of LISTs of n that started; only the result of the last one counts
}

// label is the name that a row shows: a mount shows its name with a trailing "/".
func (n *node) label() string {
	if n.kind == mountKind {
		return n.name + "/"
	}
	return n.name
}

func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// add adds a child for a path segment and keeps the children sorted.
func (n *node) add(key string, open bool) *node {
	c := n.appendChild(key, open)
	n.sortChildren()
	return c
}

// appendChild adds a child for a LIST key or a path segment, unsorted. A key that ends in "/" is
// a folder.
func (n *node) appendChild(key string, open bool) *node {
	c := &node{name: key, kind: secretKind, mount: n.mount, path: n.path + key, parent: n}
	if strings.HasSuffix(key, "/") {
		c.kind = folderKind
		c.open = open
	}
	n.children = append(n.children, c)
	return c
}

func (n *node) sortChildren() {
	slices.SortFunc(n.children, func(a, b *node) int { return cmp.Compare(a.name, b.name) })
}

// row is one visible line of the tree: a node, or a message under a node when n is nil.
type row struct {
	n     *node // nil for a message row
	depth int
	text  string // message row text ("no secrets", the error text, "loading…")
}

// tree is the model of the left panel: the mounts and the folders and secrets that are known.
type tree struct{ mounts []*node }

// newTree makes a tree with closed mounts, in the order given.
func newTree(mounts []string) *tree {
	t := &tree{}
	for _, m := range mounts {
		t.mounts = append(t.mounts, &node{name: m, kind: mountKind, mount: m})
	}
	return t
}

// rows gives the visible rows. Children of a closed node are not visible. With a filter, a node
// is shown when its name contains the filter (case-insensitive) or a visible descendant does,
// and message rows are hidden.
func (t *tree) rows(filter string) []row {
	filter = strings.ToLower(filter)
	var out []row
	for _, m := range t.mounts {
		out = append(out, visible(m, 0, filter)...)
	}
	return out
}

func visible(n *node, depth int, filter string) []row {
	var sub []row
	if n.open {
		if filter == "" {
			if text := message(n); text != "" {
				sub = append(sub, row{depth: depth + 1, text: text})
			}
		}
		for _, c := range n.children {
			sub = append(sub, visible(c, depth+1, filter)...)
		}
	}
	if filter != "" && len(sub) == 0 && !strings.Contains(strings.ToLower(n.name), filter) {
		return nil
	}
	return append([]row{{n: n, depth: depth}}, sub...)
}

// message is the text of the message row under an open node, or "".
func message(n *node) string {
	switch {
	// A LIST of a node with known children (a reload) shows no row: the children stay visible, and
	// the rows below do not move down and back while the LIST runs.
	case n.state == loading && len(n.children) == 0:
		return "loading…"
	case n.state == failed:
		return n.errText
	case n.state == loaded && n.empty && len(n.children) == 0:
		return "no secrets"
	}
	return ""
}

// merge stores a LIST result for n. Keys that are new become closed children that are not
// loaded; known children keep their state and their subtree; children that the LIST does not
// return are removed.
func (t *tree) merge(n *node, keys []string) {
	n.state = loaded
	n.empty = len(keys) == 0
	n.errText = ""
	// A successful LIST returns all keys of the level, also the ones the token cannot read. A child
	// that it does not return (a typo or an old path from g) is not on the server: remove it.
	listed := make(map[string]bool, len(keys))
	for _, k := range keys {
		listed[k] = true
	}
	n.children = slices.DeleteFunc(n.children, func(c *node) bool { return !listed[c.name] })
	known := make(map[string]bool, len(n.children)+len(keys))
	for _, c := range n.children {
		known[c.name] = true
		c.typed = false
	}
	for _, k := range keys {
		if !known[k] {
			known[k] = true
			n.appendChild(k, false)
		}
	}
	n.sortChildren()
}

// find gives the node for a path inside a mount, or nil when the tree does not know it.
func (t *tree) find(mount, path string) *node {
	n := t.mount(mount)
	for _, k := range segments(path) {
		if n == nil {
			return nil
		}
		n = n.child(k)
	}
	return n
}

// ensure gives the node for a path inside a mount. It adds the missing folders (open, not
// loaded) and the leaf. Known nodes do not change. It gives nil for an unknown mount.
//
// The nodes that ensure adds are typed. A successful LIST of the parent removes a typed node or
// clears its mark. The start of a LIST of a typed folder clears its mark too: the user opened it.
// A read of a typed secret that gives 404 removes it, and the typed folders above it that it
// leaves empty (dropTyped). A failed LIST and a Denied read remove nothing: the
// path can exist, and the token cannot see it.
func (t *tree) ensure(mount, path string) *node {
	n := t.mount(mount)
	if n == nil {
		return nil
	}
	for _, k := range segments(path) {
		c := n.child(k)
		if c == nil {
			c = n.add(k, true)
			c.typed = true
		}
		n = c
	}
	return n
}

// dropTyped removes n when it is typed, and then each typed folder above it that has no children
// left. The mount stays.
func (t *tree) dropTyped(n *node) {
	for n != nil && n.typed && n.parent != nil && len(n.children) == 0 {
		p := n.parent
		p.children = slices.DeleteFunc(p.children, func(c *node) bool { return c == n })
		n = p
	}
}

// remove removes n from the children of its parent. A mount has no parent and stays.
func (t *tree) remove(n *node) {
	if n.parent != nil {
		n.parent.children = slices.DeleteFunc(n.parent.children, func(c *node) bool { return c == n })
	}
}

// splitPath splits a full path such as "team/kv/a/" into the longest known mount that matches at
// a "/" boundary and the path inside it. Leading "/" characters are ignored, and a path of only
// "/" characters after the mount is the mount root. It refuses an unknown mount, other empty
// segments and "." or ".." segments.
func (t *tree) splitPath(full string) (mount, path string, ok bool) {
	full = strings.TrimLeft(full, "/")
	mount = t.matchMount(full)
	if mount == "" {
		return "", "", false
	}
	path = strings.TrimPrefix(full, mount)
	if strings.Trim(path, "/") == "" {
		return mount, "", true
	}
	path = strings.TrimPrefix(path, "/")
	for _, s := range segments(path) {
		// SplitAfter gives an empty segment as "/".
		if s == "/" || s == "./" || s == "../" || s == "." || s == ".." {
			return "", "", false
		}
	}
	return mount, path, true
}

// matchMount gives the longest known mount that is a prefix of full at a "/" boundary, or "".
func (t *tree) matchMount(full string) (mount string) {
	for _, m := range t.mounts {
		if (full == m.name || strings.HasPrefix(full, m.name+"/")) && len(m.name) > len(mount) {
			mount = m.name
		}
	}
	return mount
}

// unload sets each node whose LIST runs to not loaded.
func (t *tree) unload() {
	var walk func(n *node)
	walk = func(n *node) {
		if n.state == loading {
			n.state = notLoaded
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	for _, m := range t.mounts {
		walk(m)
	}
}

func (t *tree) mount(name string) *node {
	for _, m := range t.mounts {
		if m.name == name {
			return m
		}
	}
	return nil
}

// segments splits a path inside a mount into child names: "a/b/db" gives "a/", "b/", "db".
func segments(path string) []string {
	if path == "" {
		return nil
	}
	s := strings.SplitAfter(path, "/")
	if s[len(s)-1] == "" {
		s = s[:len(s)-1]
	}
	return s
}
