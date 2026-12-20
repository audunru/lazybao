package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// verOp is a version action: delete, undelete or destroy one version of the open secret.
//
// Deviations from the web UI. The web UI has a "Delete" button that opens a modal with "Delete
// this version" and "Destroy this version", and an "Undelete" button. Here the keys D, U and X do
// the same, on the version that the secret view, a row of the history or the view of a version
// shows, because the terminal has keys, not a modal. Undelete asks y/N, where the web UI does not
// ask: every write needs a confirmation (anti-goals). The web UI falls back to "Delete latest
// version" (DELETE <mount>/data/<path>) when the token cannot use <mount>/delete/<path>. lazybao
// does not: that request deletes whatever version is the latest when it arrives, which can be a
// version that somebody else wrote after the read.
type verOp int

const (
	opDelete verOp = iota
	opUndelete
	opDestroy
)

// verb gives "delete", "undelete" or "destroy".
func (o verOp) verb() string { return [...]string{"delete", "undelete", "destroy"}[o] }

// done gives "deleted", "undeleted" or "destroyed".
func (o verOp) done() string { return [...]string{"deleted", "undeleted", "destroyed"}[o] }

// running gives "deleting", "undeleting" or "destroying".
func (o verOp) running() string { return [...]string{"deleting", "undeleting", "destroying"}[o] }

// call sends the action for version n of mount/path.
func (o verOp) call(ctx context.Context, c bao.Client, mount, path string, n int) error {
	switch o {
	case opUndelete:
		return c.UndeleteVersion(ctx, mount, path, n)
	case opDestroy:
		return c.DestroyVersion(ctx, mount, path, n)
	}
	return c.DeleteVersion(ctx, mount, path, n)
}

// opOf gives the version action of the key msg.
func opOf(msg tea.KeyPressMsg) (verOp, bool) {
	switch {
	case key.Matches(msg, keyDeleteVer):
		return opDelete, true
	case key.Matches(msg, keyUndelete):
		return opUndelete, true
	case key.Matches(msg, keyDestroy):
		return opDestroy, true
	}
	return 0, false
}

// verAsk is the open question of a version action on version n. Destroy has a field, in which
// the user types n: destroy cannot be undone, so it needs more than one key (#15).
type verAsk struct {
	op    verOp
	n     int
	input textinput.Model
}

// verActMsg is the result of a version action. gen is the login and seq the read of the secret: a
// result for another one changes no view.
type verActMsg struct {
	gen, seq    int
	mount, path string
	op          verOp
	n           int
	err         error
}

// askVersion opens the question of op on version s, or gives a note when op cannot run on it.
func (b browse) askVersion(op verOp, s bao.Secret) (browse, tea.Cmd) {
	n := "version " + strconv.Itoa(s.Version)
	switch {
	case b.readOnly:
		b.sec.note = readOnlyNote
	case op == opDestroy && s.Destroyed:
		b.sec.note = n + " is already destroyed"
	case op == opDestroy:
		in := textinput.New()
		in.Prompt = "> "
		in.CharLimit = 12
		// As in the other fields: no ctrl+v, which reads the clipboard with an external program.
		in.KeyMap.Paste.SetEnabled(false)
		cmd := in.Focus()
		b.sec.vask = &verAsk{op: op, n: s.Version, input: in}
		return b, cmd
	case s.Destroyed:
		b.sec.note = n + " is destroyed"
	case op == opDelete && s.Deleted:
		b.sec.note = n + " is already deleted"
	case op == opUndelete && !s.Deleted:
		b.sec.note = n + " is not deleted"
	default:
		b.sec.vask = &verAsk{op: op, n: s.Version}
	}
	return b, nil
}

// versionAnswer handles the answer msg to the open question of a version action. y is yes; every
// other key is no. In the field of destroy, enter destroys only when the text is the version
// number, and esc cancels; the other keys are typed.
func (b browse) versionAnswer(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	a := *b.sec.vask
	if a.op == opDestroy {
		switch {
		case key.Matches(msg, keyEnter) && a.input.Value() == strconv.Itoa(a.n):
			b.sec.vask = nil
			return b.runVersionOp(a.op, a.n)
		case key.Matches(msg, keyEnter):
			b.sec.vask, b.sec.note = nil, "nothing destroyed"
			return b, nil
		case key.Matches(msg, keyCancel):
			b.sec.vask = nil
			return b, nil
		}
		var cmd tea.Cmd
		a.input, cmd = a.input.Update(msg)
		b.sec.vask = &a
		return b, cmd
	}
	b.sec.vask = nil
	if key.Matches(msg, keyYes) {
		return b.runVersionOp(a.op, a.n)
	}
	return b, nil
}

// runVersionOp starts op on version n of the open secret.
func (b browse) runVersionOp(op verOp, n int) (browse, tea.Cmd) {
	// --read-only blocks D, U and X, so no action can start. This is a second guard in the write
	// path.
	if b.readOnly {
		return b, nil
	}
	b.sec.acting = true
	b.sec.note = op.running() + " version " + strconv.Itoa(n) + "…"
	c, ctx, gen, seq, mount, path := b.client, b.ctx, b.gen, b.seq, b.sec.mount, b.sec.path
	return b, func() tea.Msg {
		err := op.call(ctx, c, mount, path, n)
		return verActMsg{gen: gen, seq: seq, mount: mount, path: path, op: op, n: n, err: err}
	}
}

// versionDone gives browse the result of a version action. A success marks the path as written,
// also when the view has changed since. The view then reads the secret again, and the open
// history its list and its open version, as the web UI refreshes the page.
func (b browse) versionDone(msg verActMsg) (browse, tea.Cmd) {
	if msg.err == nil {
		b.written[writtenKey(msg.mount, msg.path)] = true
	}
	if msg.gen != b.gen || msg.seq != b.seq || b.focus != keysFocus || !b.sec.acting {
		return b, nil
	}
	b.sec.acting = false
	if msg.err != nil {
		b.sec.note = versionOpError(msg.err, msg.op, msg.n)
		var be *bao.Error
		if errors.As(msg.err, &be) && be.Kind == bao.Denied {
			// Denied can be a dead token: the model checks it, as after a Denied save.
			return b, func() tea.Msg { return recheckMsg{} }
		}
		return b, nil
	}
	b.sec.note = msg.op.done() + " version " + strconv.Itoa(msg.n)
	cmds := []tea.Cmd{b.checkRead()}
	if b.sec.hist != nil {
		var cmd tea.Cmd
		b, cmd = b.refreshHistory()
		cmds = append(cmds, cmd)
	}
	return b, tea.Batch(cmds...)
}

// refreshHistory reads the version list of the open history again, and the open version. The
// cursor stays. The view of the open version closes until its read comes back, as when a row opens
// it: its values and flags are from before the action.
func (b browse) refreshHistory() (browse, tea.Cmd) {
	b.hseq++
	h := *b.sec.hist
	c, ctx, gen, seq, hseq, mount, path := b.client, b.ctx, b.gen, b.seq, b.hseq, b.sec.mount, b.sec.path
	cmds := []tea.Cmd{func() tea.Msg {
		l, err := c.Versions(ctx, mount, path)
		return versionsMsg{gen: gen, seq: seq, hseq: hseq, h: l, err: err}
	}}
	if h.ver != nil {
		n := h.ver.s.Version
		h.pending, h.then, h.ver = n, actView, nil
		cmds = append(cmds, func() tea.Msg {
			s, err := c.ReadVersion(ctx, mount, path, n)
			return versionMsg{gen: gen, seq: seq, hseq: hseq, s: s, err: err, then: actView}
		})
	}
	b.sec.hist = &h
	return b, tea.Batch(cmds...)
}

// vaskView renders the question of a version action in width × height, in place of the key list
// or the history.
func (v secretView) vaskView(width, height int) string {
	out := wrap(clean(v.mount+"/"+v.path), width)
	out = append(out, "")
	n := strconv.Itoa(v.vask.n)
	switch v.vask.op {
	case opDelete:
		out = append(out, wrapWords("Delete version "+n+"? It can be undeleted later. y/N", width)...)
	case opUndelete:
		out = append(out, wrapWords("Undelete version "+n+"? y/N", width)...)
	case opDestroy:
		out = append(out, wrapWords("Destroy version "+n+"?", width)...)
		out = append(out, wrapWords("It is permanently destroyed and cannot be read or recovered later.", width)...)
		out = append(out, "")
		out = append(out, wrapWords("Type "+n+" and press enter to destroy it.", width)...)
		out = append(out, v.vask.input.View())
	}
	return strings.Join(out[:min(height, len(out))], "\n")
}
