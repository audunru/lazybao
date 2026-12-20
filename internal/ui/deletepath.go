package ui

import (
	"errors"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// delAsk is the open question of d in the tree: delete the secret mount/path, its metadata and
// all its versions. The user types the full path in the field (#16).
//
// Deviations from the web UI. The web UI has "Permanently delete" in the menu of a list row and
// "Destroy all versions" in the Delete modal of the secret page, each with a plain confirm. Here
// it is only d on a secret row of the tree, the list of lazybao: in the secret view, D, U and X
// already act on one version, and d deletes a key in edit mode, so a fourth delete key there is
// easy to mix up. The typed path is the strong confirmation of the issue. Like the web UI,
// lazybao sends DELETE <mount>/metadata/<path>, which names no version: it also deletes a version
// that somebody wrote after the user looked.
type delAsk struct {
	mount, path string
	input       textinput.Model
}

// full is the path that the question shows and that the user types.
func (a delAsk) full() string { return clean(writtenKey(a.mount, a.path)) }

// deletePathMsg is the result of a delete of mount/path. gen is the login.
type deletePathMsg struct {
	gen         int
	mount, path string
	err         error
}

// askDeletePath opens the question of d on the row r, or gives a note when r is not a secret.
func (b browse) askDeletePath(r row) (browse, tea.Cmd) {
	switch {
	case b.readOnly:
		b.treeNote = readOnlyNote
		return b, nil
	case r.n == nil || r.n.kind != secretKind:
		b.treeNote = "only a secret can be deleted"
		return b, nil
	}
	in := textinput.New()
	in.Prompt = "> "
	// As in the other fields: no ctrl+v, which reads the clipboard with an external program.
	in.KeyMap.Paste.SetEnabled(false)
	in.SetWidth(b.delFieldWidth())
	cmd := in.Focus()
	b.del = &delAsk{mount: r.n.mount, path: r.n.path, input: in}
	return b, cmd
}

// deleteAnswer handles a key in the field of the question. enter deletes only when the text is the
// full path; any other text deletes nothing. esc cancels. The other keys are typed.
func (b browse) deleteAnswer(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	a := *b.del
	switch {
	case key.Matches(msg, keyEnter) && a.input.Value() == a.full():
		b.del = nil
		return b.runDeletePath(a.mount, a.path)
	case key.Matches(msg, keyEnter):
		b.del, b.treeNote = nil, "nothing deleted"
		return b, nil
	case key.Matches(msg, keyCancel):
		b.del = nil
		return b, nil
	}
	// The field scrolls in Update, so it needs the width of the panel, which can change.
	a.input.SetWidth(b.delFieldWidth())
	var cmd tea.Cmd
	a.input, cmd = a.input.Update(msg)
	b.del = &a
	return b, cmd
}

// runDeletePath starts the delete of mount/path.
func (b browse) runDeletePath(mount, path string) (browse, tea.Cmd) {
	// --read-only blocks d, so no delete can start. This is a second guard in the write path.
	if b.readOnly {
		return b, nil
	}
	b.deleting = true
	b.treeNote = "deleting " + clean(writtenKey(mount, path)) + "…"
	c, ctx, gen := b.client, b.ctx, b.gen
	return b, func() tea.Msg {
		return deletePathMsg{gen: gen, mount: mount, path: path, err: c.DeletePath(ctx, mount, path)}
	}
}

// deletePathDone gives browse the result of a delete. A success marks the path as written, also
// after a new login. With the same login, the row goes, the cursor moves to its parent, and each
// folder above it is listed again, so that a folder that is now empty goes too: the web UI goes to
// the nearest ancestor.
func (b browse) deletePathDone(msg deletePathMsg) (browse, tea.Cmd) {
	if msg.err == nil {
		b.written[writtenKey(msg.mount, msg.path)] = true
	}
	if msg.gen != b.gen || !b.deleting {
		return b, nil
	}
	b.deleting = false
	full := clean(writtenKey(msg.mount, msg.path))
	if msg.err != nil {
		b.treeNote = deletePathError(msg.err, full)
		var be *bao.Error
		if errors.As(msg.err, &be) && be.Kind == bao.Denied {
			// Denied can be a dead token: the model checks it, as after a Denied save.
			return b, func() tea.Msg { return recheckMsg{} }
		}
		return b, nil
	}
	b.treeNote = "deleted " + full
	n := b.tree.find(msg.mount, msg.path)
	if n == nil {
		return b, nil
	}
	b.keep(func() {
		if n.typed {
			// A row from g: the typed folders above it that it leaves empty go too.
			b.tree.dropTyped(n)
			return
		}
		b.tree.remove(n)
	})
	var cmds []tea.Cmd
	for p := n.parent; p != nil; p = p.parent {
		// A folder that was never listed (g opened it) has no list to refresh, and its LIST can
		// be denied.
		if p.state == notLoaded {
			continue
		}
		p.state = loading
		cmds = append(cmds, b.list(p))
	}
	return b, tea.Batch(cmds...)
}

// delView renders the question of d in width × height, in place of the path and its detail. The
// field stays visible when the height cuts the text.
func (b browse) delView(width, height int) string {
	full := b.del.full()
	out := wrap(full, width)
	out = append(out, "")
	out = append(out, wrapWords("Delete "+full+" and all its versions?", width)...)
	out = append(out, wrapWords("The secret, all its versions and its metadata are permanently deleted and cannot be read or recovered later.", width)...)
	out = append(out, "")
	out = append(out, wrapWords("Type "+full+" and press enter to delete it.", width)...)
	height = max(height, 1)
	out = append(out[:min(height-1, len(out))], b.del.input.View())
	return strings.Join(out, "\n")
}

// delFieldWidth is the width of the text in the field of d: the right panel without the prompt
// and the cursor.
func (b browse) delFieldWidth() int {
	w, _ := b.secretSize()
	return max(w-lipgloss.Width("> ")-1, 1)
}
