package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// mountsMsg is the result of ListMounts. gen is the login that asked for it.
type mountsMsg struct {
	gen    int
	mounts []string
	err    error
}

// listMsg is the result of List for a mount or a folder. gen is the login that asked for it, seq
// the number of the LIST of the node (node.lists).
type listMsg struct {
	gen, seq    int
	mount, path string
	keys        []string
	err         error
}

// browse is the screen of the ready state: the tree of mounts and paths on the left, the selected
// path on the right.
type browse struct {
	client bao.Client
	ctx    context.Context
	gen    int
	tree   *tree
	// note is shown when the tree has no mounts: "loading…", or why there are none.
	note    string
	cursor  int // index in the visible rows
	offset  int // the first visible row in the left panel
	visible int // the number of rows that the left panel shows
	// filter is the text of the filter input. It stays after enter; esc clears it. filtering is
	// true while the input has focus.
	filter    textinput.Model
	filtering bool
	// goTo is the input of g, and of n when goNew is true. Its placeholder is the folder of the
	// cursor, read at each use: a LIST can change the tree while the input is open. goErr is the
	// message on its line; typing clears it.
	goTo  textinput.Model
	going bool
	goNew bool
	goErr string
	// findIn is the input of f, and finding is true while it has focus. find is the search of f:
	// set at f, and its list shows once the search starts; nil when there is none. finds counts the
	// searches, so that a result of an earlier one is dropped.
	findIn  textinput.Model
	finding bool
	find    *search
	finds   int
	// treeNote is the help line note in tree focus (n with --read-only), until the next key.
	treeNote string
	// del is the open question of d in the tree, and deleting is true while its delete runs.
	del      *delAsk
	deleting bool
	// focus is the panel that gets the keys. sec is the secret of the right panel in key focus;
	// seq counts its reads, so that the result of an earlier read is dropped.
	focus focus
	sec   secretView
	seq   int
	// hseq counts the requests of the version history, so that the result of an earlier one is
	// dropped.
	hseq int
	// saves counts the saves, so that the result of an earlier save is dropped.
	saves int
	// checkAfterSave is true when a new login came during a save, or its check read came back
	// during a save: the check read of the new login runs after the result of the save.
	checkAfterSave bool
	// saveGen is the login of the running save, so that a Denied result of the token before a new
	// login is not taken as a result of the new token.
	saveGen int
	width   int // the width of the browse area
	// clock and hideAfter are for the idle hide of the shown values.
	clock     clock
	hideAfter time.Duration
	readOnly  bool // --read-only: the secret view does not start edit mode
	// written holds "<mount>/<path>" of each secret that a save wrote in this session. The model
	// owns it, so that it stays after a new login.
	written map[string]bool
}

// newBrowse makes the browse screen for login gen. With opts.Mounts it makes no request; else the
// command lists the mounts. clk makes the waits of the idle hide. A save adds its path to written.
func newBrowse(ctx context.Context, c bao.Client, opts Options, gen int, clk clock, written map[string]bool) (browse, tea.Cmd) {
	in := textinput.New()
	in.Prompt = "/"
	// As in the token field: no ctrl+v, which reads the clipboard with an external program.
	in.KeyMap.Paste.SetEnabled(false)
	g := textinput.New()
	g.Prompt = "go to: "
	g.KeyMap.Paste.SetEnabled(false)
	st := g.Styles()
	st.Focused.Prompt, st.Blurred.Prompt = lipgloss.NewStyle(), lipgloss.NewStyle()
	// The placeholder (the folder of the cursor) is faint, so that it does not look like typed text.
	// Faint is no color: it shows on light and dark terminals.
	st.Focused.Placeholder = lipgloss.NewStyle().Faint(true)
	g.SetStyles(st)
	fi := textinput.New()
	fi.Prompt = "key: "
	fi.KeyMap.Paste.SetEnabled(false)
	fi.SetStyles(st)
	b := browse{
		client: c, ctx: ctx, gen: gen, tree: newTree(opts.Mounts), visible: 1, filter: in, goTo: g, findIn: fi,
		clock: clk, hideAfter: opts.HideAfter, readOnly: opts.ReadOnly, written: written,
	}
	if len(opts.Mounts) > 0 {
		return b, nil
	}
	b.note = "loading…"
	return b, func() tea.Msg {
		mounts, err := c.ListMounts(ctx)
		return mountsMsg{gen: gen, mounts: mounts, err: err}
	}
}

// inputActive reports whether an input has focus, so that q and ? are typed or are answers: the
// filter, the go-to input, the field of d, the editor of a value or a question. While a save, a
// version action or the delete of a path runs, q and ? do nothing too.
func (b browse) inputActive() bool {
	return b.treeInput() || b.del != nil || b.deleting || b.focus == keysFocus && (b.sec.editorOpen() || b.sec.ask != askNone || b.sec.saving ||
		b.sec.vask != nil || b.sec.acting)
}

// asksQuit reports whether quit must go to the secret view: to ask the quit question when there
// are changes, or to answer the open question.
func (b browse) asksQuit() bool {
	return b.focus == keysFocus && (b.sec.ask != askNone || b.sec.hasChanges())
}

// quitMsg asks the model to quit: the answer yes to the quit question.
type quitMsg struct{}

// treeInput reports whether an input of the left panel has focus.
func (b browse) treeInput() bool { return b.filtering || b.going || b.finding }

// rows gives the visible rows, with the filter applied.
func (b browse) rows() []row { return b.tree.rows(b.filter.Value()) }

// inputLines is the number of lines of the left panel that an input takes: the input line, and
// the message under the go-to input.
func (b browse) inputLines() int {
	switch {
	case b.going && b.goErr != "":
		return 2
	case b.treeInput():
		return 1
	}
	return 0
}

// sizeTreeInputs gives the filter, the go-to input and the input of f the width of the left panel without their
// prompts. An input scrolls a long text in Update, so the stored input needs the width; the width
// of the copy that view draws is not enough.
func (b *browse) sizeTreeInputs() {
	leftW, _ := panelWidths(b.width)
	b.filter.SetWidth(treeInputWidth(leftW, b.filter.Prompt))
	b.goTo.SetWidth(treeInputWidth(leftW, b.goTo.Prompt))
	b.findIn.SetWidth(treeInputWidth(leftW, b.findIn.Prompt))
}

// treeInputWidth is the width of the text of an input with prompt in a left panel of leftW.
func treeInputWidth(leftW int, prompt string) int {
	return max(leftW-5-lipgloss.Width(prompt), 1)
}

// window is the number of tree rows that fit in the left panel under the input.
func (b browse) window() int {
	return max(b.visible-b.inputLines(), 1)
}

func (b browse) update(msg tea.Msg) (browse, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The size of the browse area; the borders of the panels take 2 lines.
		b.visible = max(msg.Height-2, 1)
		b.width = msg.Width
		b.scroll()
		if b.find != nil {
			b.find.scroll(b.window())
		}
		b.sec = b.sec.scroll(b.secretSize()).sized(b.secretSize())
		if b.del != nil {
			b.del.input.SetWidth(b.delFieldWidth())
		}
		b.sizeTreeInputs()
	case mountsMsg:
		if msg.gen != b.gen {
			return b, nil
		}
		if msg.err != nil || len(msg.mounts) == 0 {
			b.note = mountsError(msg.err)
			return b, nil
		}
		b.tree, b.note = newTree(msg.mounts), ""
	case listMsg:
		if msg.gen != b.gen {
			return b, nil
		}
		n := b.tree.find(msg.mount, msg.path)
		if n == nil || msg.seq != n.lists {
			return b, nil
		}
		b.keep(func() {
			if msg.err != nil {
				// A new error keeps the children that are known.
				n.state, n.errText = failed, listError(msg.err)
				return
			}
			b.tree.merge(n, msg.keys)
		})
	case readMsg:
		if msg.gen != b.gen || msg.seq != b.seq || b.focus != keysFocus {
			return b, nil
		}
		if msg.check {
			if b.sec.saving {
				// A save started before the check read came back: its result decides first. The
				// check read runs again after it, so that it sees the saved version.
				b.checkAfterSave = true
				return b, nil
			}
			b.sec = b.sec.checked(msg.s, msg.err).scroll(b.secretSize())
			return b, nil
		}
		// A path from g with no secret is no row of the tree. The secret panel keeps its text.
		var be *bao.Error
		if errors.As(msg.err, &be) && be.Status == 404 {
			n := b.tree.find(b.sec.mount, b.sec.path)
			b.keep(func() { b.tree.dropTyped(n) })
		}
		b.sec = b.sec.loaded(msg.s, msg.err).scroll(b.secretSize())
	case writeMsg:
		if msg.save != b.saves || !b.sec.saving {
			return b, nil
		}
		wasNew := b.sec.isNew
		if msg.err == nil {
			b.written[writtenKey(b.sec.mount, b.sec.path)] = true
		}
		b.sec = b.sec.saved(msg.version, msg.err).scroll(b.secretSize())
		var cmds []tea.Cmd
		if wasNew && msg.err == nil {
			cmds = append(cmds, b.showSaved())
		}
		var be *bao.Error
		switch denied := errors.As(msg.err, &be) && be.Kind == bao.Denied; {
		case denied && b.saveGen != b.gen:
			// The save had the token of the login before. The new token was checked at its login.
			b.sec.saveErr = oldTokenSaveText
		case denied:
			// Denied can be a dead token: the model checks it. A check read that waits runs after
			// that check (tokenChecked), so that a dead token keeps the changes for the next login.
			return b, func() tea.Msg { return recheckMsg{} }
		}
		if b.checkAfterSave {
			// The check read of a new login waited for the save. It comes now, after the save.
			b.checkAfterSave = false
			cmds = append(cmds, b.checkRead())
		}
		return b, tea.Batch(cmds...)
	case verActMsg:
		return b.versionDone(msg)
	case deletePathMsg:
		return b.deletePathDone(msg)
	case searchMsg:
		return b.searchDone(msg)
	case versionsMsg:
		return b.versions(msg), nil
	case versionMsg:
		return b.version(msg), nil
	case idleMsg:
		if msg.gen != b.gen || msg.seq != b.seq || b.focus != keysFocus {
			return b, nil
		}
		b.sec.waiting = false
		// No idle hide while the editor is open: it hides neither the editor nor the key list
		// under it.
		if !b.sec.anyShown() || b.sec.editorOpen() {
			return b, nil
		}
		// The idle time is not up (a key came after the timer started, or the wait is short):
		// wait again, at most idleCheck.
		if left := b.sec.idleAt.Sub(b.clock.now()); left > 0 {
			b.sec.waiting = true
			return b, b.clock.after(min(left, idleCheck), msg)
		}
		// The focus and the cursor stay.
		b.sec = b.sec.hideAll().scroll(b.secretSize())
	case tea.PasteMsg:
		if b.focus == keysFocus && (b.sec.ask != askNone || b.sec.vask != nil) {
			return b, nil
		}
		if b.focus == keysFocus && b.sec.editorOpen() {
			var cmd tea.Cmd
			b.sec, cmd = b.sec.editorInput(msg)
			return b, cmd
		}
		if b.going {
			return b.goInput(msg)
		}
		if b.filtering {
			return b.filterInput(msg)
		}
		if b.finding {
			return b.findInput(msg)
		}
	case tea.KeyPressMsg:
		if b.focus == keysFocus {
			return b.secretKey(msg)
		}
		// While a delete runs, its note stays and no key starts anything; the model handles
		// ctrl+c.
		if b.deleting {
			return b, nil
		}
		if b.del != nil {
			return b.deleteAnswer(msg)
		}
		b.treeNote = ""
		if b.going {
			return b.goKey(msg)
		}
		if b.filtering {
			return b.filterKey(msg)
		}
		if b.finding {
			return b.findKey(msg)
		}
		if b.find != nil {
			return b.searchKey(msg)
		}
		return b.key(msg)
	}
	return b, nil
}

// filterKey handles a key while the filter input has focus. Every key goes to the input, except
// enter (keep the filter) and esc (clear it).
func (b browse) filterKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	switch {
	case key.Matches(msg, keyEnter):
		b.filtering = false
		b.filter.Blur()
		b.scroll()
		return b, nil
	case key.Matches(msg, keyEsc):
		b.filtering = false
		b.filter.Blur()
		b.keep(b.filter.Reset)
		return b, nil
	}
	return b.filterInput(msg)
}

// filterInput gives msg to the input. The cursor stays on its node. When the text changes and
// the node of the cursor does not match the new text, the cursor moves to the first match.
func (b browse) filterInput(msg tea.Msg) (browse, tea.Cmd) {
	b.sizeTreeInputs()
	var cmd tea.Cmd
	before := b.filter.Value()
	b.keep(func() { b.filter, cmd = b.filter.Update(msg) })
	if v := b.filter.Value(); v != before && v != "" && !b.cursorMatches(v) {
		b.cursor, b.offset = firstMatch(b.rows(), v), 0
	}
	b.scroll()
	return b, cmd
}

// cursorMatches reports whether the row of the cursor is a node whose own name matches filter.
func (b browse) cursorMatches(filter string) bool {
	rows := b.rows()
	return b.cursor < len(rows) && rows[b.cursor].n != nil &&
		strings.Contains(strings.ToLower(rows[b.cursor].n.name), strings.ToLower(filter))
}

// firstMatch is the index of the first row whose own name matches the filter, else 0.
func firstMatch(rows []row, filter string) int {
	filter = strings.ToLower(filter)
	for i, r := range rows {
		if r.n != nil && strings.Contains(strings.ToLower(r.n.name), filter) {
			return i
		}
	}
	return 0
}

func (b browse) key(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	switch {
	case key.Matches(msg, keyFilter):
		b.filtering = true
		return b, b.filter.Focus()
	case key.Matches(msg, keyGoTo):
		return b.openGoTo(false, "go to: ")
	case key.Matches(msg, keyFind):
		return b.openFind()
	case key.Matches(msg, keyNew) && b.readOnly:
		b.treeNote = readOnlyNote
		return b, nil
	case key.Matches(msg, keyNew):
		return b.openGoTo(true, "new: ")
	case key.Matches(msg, keyDeletePath):
		var r row
		if rows := b.rows(); len(rows) > 0 {
			r = rows[b.cursor]
		}
		return b.askDeletePath(r)
	case key.Matches(msg, keyEsc):
		if b.filter.Value() != "" {
			b.keep(b.filter.Reset)
		}
		return b, nil
	}
	rows := b.rows()
	if len(rows) == 0 {
		return b, nil
	}
	r := rows[b.cursor]
	switch {
	case key.Matches(msg, keyDown):
		b.cursor = min(b.cursor+1, len(rows)-1)
	case key.Matches(msg, keyUp):
		b.cursor = max(b.cursor-1, 0)
	case key.Matches(msg, keyOpen):
		// A closed mount or folder is listed each time it opens, as the web UI loads the list each
		// time a folder opens. An open folder is listed only when it is not loaded (g opened it) or
		// its LIST failed: close and open it to load it again.
		if r.n == nil {
			// A message row is right under its node. On the row of a failed LIST, enter lists the
			// node again, as the text of the row says.
			if p := rows[max(b.cursor-1, 0)].n; p != nil && p.state == failed {
				p.state = loading
				return b, b.list(p)
			}
			return b, nil
		}
		if r.n.kind == secretKind {
			return b.open(r.n.mount, r.n.path)
		}
		wasOpen := r.n.open
		r.n.open = true
		if !wasOpen || r.n.state == notLoaded || r.n.state == failed {
			r.n.state = loading
			return b, b.list(r.n)
		}
	case key.Matches(msg, keyClose):
		if r.n != nil && r.n.kind != secretKind && r.n.open {
			b.keep(func() { r.n.open = false })
			return b, nil
		}
		// A message row is right under its node; else go to the parent node.
		parent := rows[max(b.cursor-1, 0)].n
		if r.n != nil {
			parent = r.n.parent
		}
		if i := index(rows, parent); i >= 0 {
			b.cursor = i
		}
	}
	b.scroll()
	return b, nil
}

// openGoTo opens the go-to input with prompt: for g, or for n when isNew is true.
func (b browse) openGoTo(isNew bool, prompt string) (browse, tea.Cmd) {
	b.going, b.goNew, b.goErr = true, isNew, ""
	b.goTo.Prompt = prompt
	b.sizeTreeInputs()
	b.goTo.SetValue("")
	b.scroll()
	return b, b.goTo.Focus()
}

// open starts the read of the secret mount/path and moves the focus to its keys.
func (b browse) open(mount, path string) (browse, tea.Cmd) { return b.openAt(mount, path, "") }

// openAt is open with the cursor on the key name at when the secret has it.
func (b browse) openAt(mount, path, at string) (browse, tea.Cmd) {
	b.seq++
	b.focus, b.sec = keysFocus, newSecretView(mount, path)
	b.sec.readOnly, b.sec.at = b.readOnly, at
	c, ctx, gen, seq := b.client, b.ctx, b.gen, b.seq
	return b, func() tea.Msg {
		s, err := c.Read(ctx, mount, path)
		return readMsg{gen: gen, seq: seq, s: s, err: err}
	}
}

// relogin gives browse to login gen, after a new login with changes. The tree and the secret view
// stay. The open secret is read again with the new token, as a check that the token can read it.
// The text of a Denied save goes: it is about the old token. A conflict stays. The values hide,
// because the idle timer of the old login is dropped. An open question closes: it was asked before
// the new login. A LIST that ran is dropped too (its result has the old gen), so its folder is not
// loaded again: enter lists it. While a save runs, the check read waits for its result (see
// checkAfterSave), so that it sees the saved version, and so that a failed save is checked too.
func (b browse) relogin(gen int) (browse, tea.Cmd) {
	b.gen = gen
	b.tree.unload()
	b.seq++
	if b.sec.saveErr == deniedSaveText {
		b.sec.saveErr = ""
	}
	// The history closes: a read of it that runs has the old login. So does the question of a
	// version action. The result of a version action that runs changes no view (it has the old
	// gen), so the view does not wait for it.
	b.sec.waiting, b.sec.ask, b.sec.hist, b.sec.vask, b.sec.acting = false, askNone, nil, nil, false
	// The same for the question of d and a delete that runs, and for the search of f: its next
	// result has the old gen, so the walk would wait for ever.
	b.del, b.deleting = nil, false
	b.find, b.finding = nil, false
	b.sec = b.sec.hideAll()
	if b.sec.saving {
		b.checkAfterSave = true
		return b, nil
	}
	b.checkAfterSave = false
	return b, b.checkRead()
}

// tokenChecked runs the check read that waits, after the token check of a Denied save found the
// token alive.
func (b browse) tokenChecked() (browse, tea.Cmd) {
	if !b.checkAfterSave {
		return b, nil
	}
	b.checkAfterSave = false
	return b, b.checkRead()
}

// checkRead reads the open secret again, as the check read after a new login.
func (b browse) checkRead() tea.Cmd {
	c, ctx, gen, seq, mount, path := b.client, b.ctx, b.gen, b.seq, b.sec.mount, b.sec.path
	return func() tea.Msg {
		s, err := c.Read(ctx, mount, path)
		return readMsg{gen: gen, seq: seq, s: s, err: err, check: true}
	}
}

// secretKey handles a key in key focus. Back to the tree drops the secret, not only the shown
// values. The model handles q and ctrl+c, and gives them here only when they ask or answer the
// quit question. While a value is shown, each key moves the end of the idle time. One timer waits
// at a time, so that keys do not start a timer each.
func (b browse) secretKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	if b.sec.vask != nil {
		return b.versionAnswer(msg)
	}
	if b.sec.ask != askNone {
		return b.answer(msg)
	}
	if (b.sec.saving || b.sec.acting) && !key.Matches(msg, keyCtrlC) {
		return b, nil
	}
	if b.sec.hist != nil {
		b.sec.note = ""
		var cmd tea.Cmd
		b, cmd = b.historyKey(msg)
		return b.afterKey(cmd)
	}
	if key.Matches(msg, keyVersions) && b.sec.canHistory() {
		b.sec.note = ""
		return b.openHistory()
	}
	if op, ok := opOf(msg); ok && b.sec.canHistory() {
		b.sec.note = ""
		return b.askVersion(op, b.sec.s)
	}
	switch {
	// q in the editor is typed. ctrl+c comes here only when there are changes.
	case key.Matches(msg, keyCtrlC) || !b.sec.editorOpen() && key.Matches(msg, keyQuit):
		// The note of a copy goes, so that the help line shows the answers.
		b.sec.ask, b.sec.note = askQuit, ""
		return b, nil
	// In the editor, h and esc go to the editor. In edit mode, esc is discard, not back.
	case !b.sec.editorOpen() && key.Matches(msg, keyBack) && (!b.sec.editing || !key.Matches(msg, keyDiscard)):
		if b.sec.hasChanges() {
			b.sec.ask, b.sec.note = askLeave, ""
			return b, nil
		}
		b.focus, b.sec = treeFocus, secretView{}
		return b, nil
	}
	var cmd tea.Cmd
	b.sec, cmd = b.sec.key(msg)
	if b.sec.isNew && !b.sec.editing {
		// esc without changes on a new path: there is no secret to show, so back to the tree.
		b.focus, b.sec = treeFocus, secretView{}
		return b, nil
	}
	return b.afterKey(cmd)
}

// afterKey fits the secret view to its panel after a key, and moves the end of the idle time while
// a value is shown.
func (b browse) afterKey(cmd tea.Cmd) (browse, tea.Cmd) {
	b.sec = b.sec.scroll(b.secretSize()).sized(b.secretSize())
	if b.sec.anyShown() && !b.sec.editorOpen() {
		b.sec.idleAt = b.clock.now().Add(b.hideAfter)
		if !b.sec.waiting {
			b.sec.waiting = true
			cmd = tea.Batch(cmd, b.clock.after(min(b.hideAfter, idleCheck), idleMsg{gen: b.gen, seq: b.seq}))
		}
	}
	return b, cmd
}

// answer handles the answer msg to the open question. Discard reads the secret again, so that the
// user sees the latest version.
func (b browse) answer(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	k := b.sec.ask
	var res askResult
	if b.sec, res = b.sec.answer(msg); res == answerNo {
		return b, nil
	}
	switch {
	case k == askDiscard && b.sec.isNew:
		// A new path has no secret to read again.
		b.focus, b.sec = treeFocus, secretView{}
	case k == askDiscard:
		return b.open(b.sec.mount, b.sec.path)
	case k == askLeave:
		b.focus, b.sec = treeFocus, secretView{}
	case k == askQuit:
		return b, func() tea.Msg { return quitMsg{} }
	case k == askSave && len(b.sec.staged) == 0:
		// A save that leaves no keys asks a second time.
		b.sec.ask = askEmpty
	case k == askSave, k == askEmpty:
		return b.save()
	}
	return b, nil
}

// save starts the write of the staged data: a full write with cas set to the version that the
// user read.
func (b browse) save() (browse, tea.Cmd) {
	// --read-only blocks e, so no save can start. This is a second guard in the write path.
	if b.readOnly {
		return b, nil
	}
	b.saves++
	b.saveGen = b.gen
	b.sec.saving, b.sec.saveErr = true, ""
	c, ctx, save := b.client, b.ctx, b.saves
	mount, path, data, cas := b.sec.mount, b.sec.path, b.sec.staged, b.sec.s.Version
	return b, func() tea.Msg {
		version, err := c.Write(ctx, mount, path, data, cas)
		return writeMsg{save: save, version: version, err: err}
	}
}

// secretSize is the size of the inside of the right panel: without the borders and the left
// padding.
func (b browse) secretSize() (width, height int) {
	_, rightW := panelWidths(b.width)
	return rightW - 3, b.visible
}

// panelWidths gives the widths of the left and the right panel in a browse area of width.
func panelWidths(width int) (left, right int) {
	left = max(width*2/5, 24)
	return left, max(width-left, 4)
}

// folderOfCursor is the full path of the folder of the cursor row, for the go-to input.
func (b browse) folderOfCursor() string {
	n := b.folderNode()
	if n == nil {
		return ""
	}
	return clean(n.mount + "/" + n.path)
}

// folderNode is the mount or folder of the cursor row: the node itself, the node of a message
// row, or the parent of a secret. It is nil when there is no row.
func (b browse) folderNode() *node {
	rows := b.rows()
	if b.cursor >= len(rows) {
		return nil
	}
	n := rows[b.cursor].n
	if n == nil && b.cursor > 0 {
		n = rows[b.cursor-1].n
	}
	if n != nil && n.kind == secretKind {
		n = n.parent
	}
	return n
}

// goKey handles a key while the go-to input has focus. Every key goes to the input, except enter
// (go to the path), tab (put the folder of the placeholder in the input) and esc (close).
func (b browse) goKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	switch {
	case key.Matches(msg, keyEnter) && b.goNew:
		return b.newEnter()
	case key.Matches(msg, keyEnter):
		return b.goEnter()
	case key.Matches(msg, keyTab):
		b.goErr = ""
		b.sizeTreeInputs()
		b.goTo.SetValue(b.folderOfCursor())
		b.goTo.CursorEnd()
		return b, nil
	case key.Matches(msg, keyEsc):
		b.going = false
		b.goTo.Blur()
		b.scroll()
		return b, nil
	}
	return b.goInput(msg)
}

func (b browse) goInput(msg tea.Msg) (browse, tea.Cmd) {
	b.sizeTreeInputs()
	var cmd tea.Cmd
	b.goErr = ""
	b.goTo, cmd = b.goTo.Update(msg)
	return b, cmd
}

// goEnter goes to the typed path, or to the placeholder when the input is empty. A folder is added
// with the folders above it, opened and listed, also when it is loaded; the folders above are not
// listed. A secret is added and selected. An error stays on the input line.
func (b browse) goEnter() (browse, tea.Cmd) {
	v := b.goTo.Value()
	if v == "" {
		v = b.folderOfCursor()
	}
	full := clean(v)
	mount, path, ok := b.tree.splitPath(full)
	if !ok {
		b.goErr = "not a valid path"
		if b.tree.matchMount(strings.TrimLeft(full, "/")) == "" {
			b.goErr = "unknown mount"
		}
		return b, nil
	}
	// A known folder typed without its trailing "/" is the folder, as LIST keys end in "/".
	if path != "" && !strings.HasSuffix(path, "/") && b.tree.find(mount, path+"/") != nil {
		path += "/"
	}
	b.going = false
	b.goTo.Blur()
	b.filter.Reset()
	n := b.tree.ensure(mount, path)
	for p := n.parent; p != nil; p = p.parent {
		p.open = true
	}
	var cmd tea.Cmd
	if n.kind != secretKind {
		n.open = true
		n.state = loading
		cmd = b.list(n)
	}
	if i := index(b.rows(), n); i >= 0 {
		b.cursor = i
	}
	b.scroll()
	return b, cmd
}

// newEnter opens edit mode on an empty secret at the typed path, or at the placeholder when the
// input is empty. The path must name a secret in a known mount, not a folder, and the tree must
// not know a secret there. An error stays on the input line. No request runs: the first save
// writes the secret with cas 0, and OpenBao refuses it when the path has a secret.
//
// Deviation from the web UI: the web UI has a path field, inside the mount, in its create form.
// Here it is the go-to input with the full path, so that the placeholder and tab work as in g.
func (b browse) newEnter() (browse, tea.Cmd) {
	v := b.goTo.Value()
	if v == "" {
		v = b.folderOfCursor()
	}
	full := clean(v)
	mount, path, ok := b.tree.splitPath(full)
	switch {
	case !ok && b.tree.matchMount(strings.TrimLeft(full, "/")) == "":
		b.goErr = "unknown mount"
	case !ok:
		b.goErr = "not a valid path"
	case path == "" || strings.HasSuffix(path, "/"):
		b.goErr = "add the secret name"
	case b.isSecret(mount, path):
		b.goErr = "a secret exists here"
	default:
		b.going = false
		b.goTo.Blur()
		b.seq++
		b.focus = keysFocus
		b.sec = secretView{mount: mount, path: path, isNew: true, readOnly: b.readOnly}.startEdit()
		b.sec = b.sec.scroll(b.secretSize()).sized(b.secretSize())
		b.scroll()
	}
	return b, nil
}

// isSecret reports whether the tree knows a secret at mount/path.
func (b browse) isSecret(mount, path string) bool {
	n := b.tree.find(mount, path)
	return n != nil && n.kind == secretKind
}

// showSaved adds the secret that a save made at a new path to the tree, with the folders above
// it, and moves the cursor to it. The server has them now, so they are not typed. The filter
// clears, as after g, so that the row is visible. Each folder above it opens, and the command
// lists each one that is not loaded: an open folder that was never listed would show only the new
// secret. A LIST of a folder above that runs can have started before the write, and its result
// would remove the new node, so that folder is listed again too, and the result of the old LIST is
// dropped.
//
// g does not list the folders above a typed path. Here the path is on the server, and the user
// sees the folders open, so they must show their content.
func (b *browse) showSaved() tea.Cmd {
	b.filter.Reset()
	n := b.tree.ensure(b.sec.mount, b.sec.path)
	if n == nil {
		return nil
	}
	var cmds []tea.Cmd
	for p := n; p != nil; p = p.parent {
		p.typed = false
		if p == n {
			continue
		}
		p.open = true
		if p.state != loaded {
			p.state = loading
			cmds = append(cmds, b.list(p))
		}
	}
	if i := index(b.rows(), n); i >= 0 {
		b.cursor = i
	}
	b.scroll()
	return tea.Batch(cmds...)
}

// list starts the LIST of n. The result goes to the node with the same mount and path, also when
// the user closed it. n is no longer typed: the user opened it, so a 404 read under it does not
// remove it, also when its LIST fails or a new login drops the result.
func (b browse) list(n *node) tea.Cmd {
	n.typed = false
	n.lists++
	c, ctx, gen, seq, mount, path := b.client, b.ctx, b.gen, n.lists, n.mount, n.path
	return func() tea.Msg {
		keys, err := c.List(ctx, mount, path)
		return listMsg{gen: gen, seq: seq, mount: mount, path: path, keys: keys, err: err}
	}
}

// keep runs change and keeps the cursor on the same row when the rows above it change.
func (b *browse) keep(change func()) {
	rows := b.rows()
	var sel *node
	msgRow := false
	if b.cursor < len(rows) {
		sel, msgRow = rows[b.cursor].n, rows[b.cursor].n == nil
		if msgRow && b.cursor > 0 {
			sel = rows[b.cursor-1].n
		}
	}
	change()
	rows = b.rows()
	// A node that is not shown now (a filter hides a closed folder) gives its nearest shown parent.
	for sel != nil && index(rows, sel) < 0 {
		sel, msgRow = sel.parent, false
	}
	if i := index(rows, sel); i >= 0 {
		if msgRow && i+1 < len(rows) && rows[i+1].n == nil {
			i++
		}
		b.cursor = i
	}
	b.scroll()
}

// scroll keeps the cursor in the rows and in the window of the left panel.
func (b *browse) scroll() {
	n := len(b.rows())
	b.cursor = max(min(b.cursor, n-1), 0)
	b.offset = min(b.offset, max(n-b.window(), 0))
	b.offset = max(min(b.offset, b.cursor), b.cursor-b.window()+1, 0)
}

func index(rows []row, n *node) int {
	if n == nil {
		return -1
	}
	for i, r := range rows {
		if r.n == n {
			return i
		}
	}
	return -1
}

// view renders the two panels in width × height.
func (b browse) view(width, height int) string {
	height = max(height, 3)
	leftW, rightW := panelWidths(width)
	inner := height - 2
	// MaxHeight cuts a right panel with wrapped lines, so that the screen keeps its size.
	panel := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Height(height).MaxHeight(height)

	if b.find != nil && !b.finding {
		left, title, r := b.searchView(rightW-3, inner)
		if b.focus == keysFocus {
			r = b.sec.view(rightW-3, inner)
		}
		return lipgloss.JoinHorizontal(lipgloss.Top,
			treePanel(title, left, leftW, height), panel.Width(rightW).PaddingLeft(1).Render(r))
	}
	rows := b.rows()
	var left []string
	var path, detail string
	if b.treeInput() {
		in := b.filter
		switch {
		case b.going:
			in = b.goTo
		case b.finding:
			in = b.findIn
		}
		w := treeInputWidth(leftW, in.Prompt)
		if b.going {
			// The input cuts a long placeholder at its end. The end of the folder is where enter
			// goes, so the placeholder is cut at its start.
			in.Placeholder = cutStart(b.folderOfCursor(), w)
		}
		left = append(left, in.View())
		if b.going && b.goErr != "" {
			left = append(left, b.goErr)
		}
		inner -= b.inputLines()
	}
	if len(rows) == 0 {
		note := b.note
		if len(b.tree.mounts) > 0 {
			note = "no match"
		}
		left, detail = append(left, "  "+note), note
	}
	top := max(min(b.offset, b.cursor), b.cursor-inner+1, 0)
	for i := top; i < len(rows) && i < top+inner; i++ {
		left = append(left, rowLine(rows[i], i == b.cursor, b.focus, b.written))
	}
	if b.cursor < len(rows) {
		path, detail = selected(rows, b.cursor)
	}
	title := "secrets"
	if f := b.filter.Value(); f != "" {
		title += " /" + clean(f)
	}
	if i, n := position(rows, b.cursor); n > 0 {
		title += " " + strconv.Itoa(i) + "/" + strconv.Itoa(n)
	}
	if b.finding {
		title = "find in " + clean(writtenKey(b.find.mount, b.find.root))
	}
	r := path
	if path != "" && detail != "" {
		r += "\n\n"
	}
	r += splitLong(detail, rightW-3)
	if b.focus == keysFocus {
		r = b.sec.view(rightW-3, inner)
	}
	if b.del != nil {
		r = b.delView(rightW-3, inner)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		treePanel(title, left, leftW, height), panel.Width(rightW).PaddingLeft(1).Render(r))
}

// treePanel renders the left panel with title in its top border. Lip Gloss has no border titles,
// so the top border is drawn here.
//
// Each row stays one line, and a row that does not fit is cut and ends in "…". The design shows a
// long message row past the panel edge; a terminal cannot do that, and wrapped rows would break
// the scroll model (one row per line). The right panel shows the full message of the selected
// node.
func treePanel(title string, lines []string, width, height int) string {
	inner := width - 2
	for i, l := range lines {
		lines[i] = cut(l, inner)
	}
	title = cut(" "+title+" ", inner)
	head := "┌" + title + strings.Repeat("─", inner-lipgloss.Width(title)) + "┐"
	body := lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, true, true).
		Width(width).Height(height - 1).MaxHeight(height - 1).Render(strings.Join(lines, "\n"))
	return head + "\n" + body
}

// cutStart cuts s at its start to width cells. A cut s starts with "…".
func cutStart(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	runes := []rune(s)
	n, i := 0, len(runes)
	for i > 0 {
		w := lipgloss.Width(string(runes[i-1]))
		if n+w > width-1 {
			break
		}
		n += w
		i--
	}
	return "…" + string(runes[i:])
}

// cut shortens s to width cells; a cut text ends in "…".
func cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if n+w > width-1 {
			break
		}
		b.WriteRune(r)
		n += w
	}
	return b.String() + "…"
}

// rowLine is the text of a tree row: the cursor marker, the indent, the open marker and the name.
// The cursor marker is "· " while the keys have focus, so that only the panel with the focus shows
// "> ". A secret in written has "* " in the place of the open marker.
func rowLine(r row, cursor bool, f focus, written map[string]bool) string {
	cur := "  "
	switch {
	case cursor && f == keysFocus:
		cur = "· "
	case cursor:
		cur = "> "
	}
	indent := strings.Repeat("  ", r.depth)
	if r.n == nil {
		return cur + indent + "  " + clean(r.text)
	}
	marker := "  "
	if r.n.kind == secretKind && written[writtenKey(r.n.mount, r.n.path)] {
		marker = "* "
	}
	if r.n.kind != secretKind {
		marker = "▸ "
		if r.n.open {
			marker = "▾ "
		}
	}
	return cur + indent + marker + clean(r.n.label())
}

// position gives the number of the cursor's node among the node rows, from 1, and the number of
// node rows. A message row counts as its node, the row above it.
func position(rows []row, cursor int) (i, n int) {
	for j, r := range rows {
		if r.n == nil {
			continue
		}
		n++
		if j <= cursor {
			i = n
		}
	}
	return max(i, 1), n
}

// selected gives the full path of the row at i and the message to show with it. A message row
// gives the path of its node, which is the row above it.
func selected(rows []row, i int) (path, detail string) {
	n := rows[i].n
	if n == nil {
		detail = rows[i].text
		if i == 0 {
			return "", clean(detail)
		}
		n = rows[i-1].n
	} else if n.state == failed {
		detail = n.errText
	}
	path = n.mount + "/" + n.path
	return clean(path), clean(detail)
}

// splitLong puts each " · " part of s on its own line when s is wider than width, so that a hint
// is not broken in the middle.
func splitLong(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	return strings.ReplaceAll(s, " · ", "\n")
}
