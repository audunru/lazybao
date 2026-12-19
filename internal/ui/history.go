package ui

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// createdFormat is the format of the created time of a version, as the web UI shows it
// ("MMM dd, yyyy hh:mm a"), in local time.
const createdFormat = "Jan 02, 2006 03:04 PM"

// history is the version history of the open secret. It takes the place of the key list: the
// version list, and over it the view of one version (ver) or a diff (diff, over ver when it was
// opened from there).
//
// Deviation from the web UI: the web UI has a menu on each row with "View version N" and "Create
// new version from N". Here keys do the same on the row of the cursor, because the terminal has
// no mouse.
type history struct {
	loading bool
	errText string // the text of a failed read of the list
	list    bao.History
	cursor  int
	top     int // the first visible line of the list
	// pending is the version whose read runs, 0 when none. then is what its result opens.
	pending int
	then    histAct
	readErr string // the text of a failed read of a version, until the next key
	// ver is the view of one version, in the way of the view of the current version: values
	// masked, enter shows one. It is nil while the list shows.
	ver  *secretView
	diff *diffView
}

// histAct is what a version of the list opens.
type histAct int

const (
	actView histAct = iota // the view of the version
	actDiff                // the diff of the version against the version that the user read
	actEdit                // edit mode with the data of the version: a new version from it
)

// versionsMsg is the result of Versions. gen is the login, seq the read of the secret, hseq the
// history request of browse: a result of an earlier one is dropped.
type versionsMsg struct {
	gen, seq, hseq int
	h              bao.History
	err            error
}

// versionMsg is the result of ReadVersion, with the same keys as versionsMsg. then is what it
// opens.
type versionMsg struct {
	gen, seq, hseq int
	s              bao.Secret
	err            error
	then           histAct
}

// canHistory reports whether v opens the version history: a secret that was read, also when its
// current version is deleted or destroyed (the history is the way to an older version then). A new
// path has no versions, and edit mode has staged changes.
func (v secretView) canHistory() bool {
	return !v.loading && v.errText == "" && !v.isNew && !v.editing
}

// anyShown reports whether the history shows a value.
func (h history) anyShown() bool {
	return h.ver != nil && h.ver.anyShown() || h.diff != nil && slices.Contains(h.diff.shown, true)
}

// hideAll gives the history with all values hidden.
func (h history) hideAll() history {
	if h.ver != nil {
		ver := h.ver.hideAll()
		h.ver = &ver
	}
	if h.diff != nil {
		d := *h.diff
		d.shown = make([]bool, len(d.keys))
		h.diff = &d
	}
	return h
}

// openHistory opens the version history of the open secret and starts the read of its list.
func (b browse) openHistory() (browse, tea.Cmd) {
	b.hseq++
	b.sec.hist = &history{loading: true}
	c, ctx, gen, seq, hseq, mount, path := b.client, b.ctx, b.gen, b.seq, b.hseq, b.sec.mount, b.sec.path
	return b, func() tea.Msg {
		h, err := c.Versions(ctx, mount, path)
		return versionsMsg{gen: gen, seq: seq, hseq: hseq, h: h, err: err}
	}
}

// forHistory reports whether a result with gen, seq and hseq is for the history that is open.
func (b browse) forHistory(gen, seq, hseq int) bool {
	return gen == b.gen && seq == b.seq && hseq == b.hseq && b.focus == keysFocus && b.sec.hist != nil
}

// versions gives the history the result of its list.
func (b browse) versions(msg versionsMsg) browse {
	if !b.forHistory(msg.gen, msg.seq, msg.hseq) {
		return b
	}
	h := *b.sec.hist
	h.loading = false
	if msg.err != nil {
		h.errText = historyError(msg.err)
	} else {
		h.list = msg.h
		// The list of a refresh after a version action keeps the cursor.
		h.cursor = min(h.cursor, max(len(h.list.Versions)-1, 0))
	}
	b.sec.hist = &h
	b.sec = b.sec.scroll(b.secretSize())
	return b
}

// version gives the history the result of the read of a version.
func (b browse) version(msg versionMsg) browse {
	if !b.forHistory(msg.gen, msg.seq, msg.hseq) || b.sec.hist.pending == 0 {
		return b
	}
	h := *b.sec.hist
	n := h.pending
	h.pending = 0
	b.sec.hist = &h
	if msg.err != nil {
		h.readErr = versionError(msg.err, n)
		return b
	}
	b = b.apply(msg.then, msg.s)
	b.sec = b.sec.scroll(b.secretSize())
	return b
}

// historyKey handles a key while the history is open.
func (b browse) historyKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	h := *b.sec.hist
	h.readErr = ""
	b.sec.hist = &h
	if h.diff != nil {
		return b.diffKey(msg), nil
	}
	if h.ver != nil {
		return b.versionKey(msg)
	}
	switch {
	case key.Matches(msg, keyBack) && h.pending > 0:
		// The result of the read that runs is dropped: version drops a result while no read is
		// pending, and each new read counts hseq up. hseq stays, so that the list of a refresh
		// still comes.
		h.pending = 0
	case key.Matches(msg, keyBack):
		b.hseq++
		b.sec.hist = nil
		return b, nil
	case h.pending > 0 || len(h.list.Versions) == 0:
		return b, nil
	case key.Matches(msg, keyDown):
		h.cursor = min(h.cursor+1, len(h.list.Versions)-1)
	case key.Matches(msg, keyUp):
		h.cursor = max(h.cursor-1, 0)
	case key.Matches(msg, keyShow):
		return b.act(h.list.Versions[h.cursor], actView)
	case key.Matches(msg, keyDiff):
		return b.act(h.list.Versions[h.cursor], actDiff)
	case key.Matches(msg, keyEdit):
		return b.act(h.list.Versions[h.cursor], actEdit)
	}
	if op, ok := opOf(msg); ok {
		r := h.list.Versions[h.cursor]
		return b.askVersion(op, bao.Secret{Version: r.Number, Deleted: r.Deleted, Destroyed: r.Destroyed})
	}
	return b, nil
}

// diffKey handles a key in the diff.
func (b browse) diffKey(msg tea.KeyPressMsg) browse {
	h := b.sec.hist
	d := *h.diff
	switch {
	case key.Matches(msg, keyBack):
		h.diff = nil
		return b
	case len(d.keys) == 0:
	case key.Matches(msg, keyDown):
		d.cursor = min(d.cursor+1, len(d.keys)-1)
	case key.Matches(msg, keyUp):
		d.cursor = max(d.cursor-1, 0)
	case key.Matches(msg, keyShow):
		d.shown = slices.Clone(d.shown)
		d.shown[d.cursor] = !d.shown[d.cursor]
	}
	h.diff = &d
	return b
}

// versionKey handles a key in the view of one version. The view handles the keys of the view of
// the current version: move, show, show all and copy.
func (b browse) versionKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	h := b.sec.hist
	if key.Matches(msg, keyBack) {
		h.ver = nil
		return b, nil
	}
	if key.Matches(msg, keyDiff) {
		return b.apply(actDiff, h.ver.s), nil
	}
	if key.Matches(msg, keyEdit) {
		return b.apply(actEdit, h.ver.s), nil
	}
	if op, ok := opOf(msg); ok {
		return b.askVersion(op, h.ver.s)
	}
	ver, cmd := h.ver.key(msg)
	// The note of a copy shows in the help line, which shows the note of the secret.
	b.sec.note, ver.note = ver.note, ""
	h.ver = &ver
	return b, cmd
}

// act opens version r with a: from the data that the view has, else after a read of the version.
func (b browse) act(r bao.Version, a histAct) (browse, tea.Cmd) {
	if note := b.diffRefused(); a == actDiff && note != "" {
		b.sec.note = note
		return b, nil
	}
	if a == actEdit && b.readOnly {
		b.sec.note = readOnlyNote
		return b, nil
	}
	if s, ok := b.known(r); ok {
		return b.apply(a, s), nil
	}
	b.hseq++
	h := b.sec.hist
	h.pending, h.then = r.Number, a
	c, ctx, gen, seq, hseq, mount, path := b.client, b.ctx, b.gen, b.seq, b.hseq, b.sec.mount, b.sec.path
	return b, func() tea.Msg {
		s, err := c.ReadVersion(ctx, mount, path, r.Number)
		return versionMsg{gen: gen, seq: seq, hseq: hseq, s: s, err: err, then: a}
	}
}

// known gives version r without a request: the version that the user read, or a version that the
// list says is deleted or destroyed (it has no data).
func (b browse) known(r bao.Version) (bao.Secret, bool) {
	switch {
	case r.Number == b.sec.s.Version:
		return b.sec.s, true
	case r.Deleted || r.Destroyed:
		return bao.Secret{Version: r.Number, Deleted: r.Deleted, Destroyed: r.Destroyed}, true
	}
	return bao.Secret{}, false
}

// apply opens version s with a.
func (b browse) apply(a histAct, s bao.Secret) browse {
	h := b.sec.hist
	switch a {
	case actView:
		ver := newSecretView(b.sec.mount, b.sec.path).loaded(s, nil)
		ver.current = h.list.Current
		h.ver = &ver
	case actDiff:
		base := b.sec.s
		switch {
		case b.diffRefused() != "":
			b.sec.note = b.diffRefused()
		case s.Destroyed:
			b.sec.note = "no diff: version " + strconv.Itoa(s.Version) + " is destroyed"
		case s.Deleted:
			b.sec.note = "no diff: version " + strconv.Itoa(s.Version) + " is deleted"
		case s.Version == base.Version:
			b.sec.note = "no diff: version " + strconv.Itoa(s.Version) + " is the version that you read"
		case s.Version > base.Version:
			// A version that was written after the read: the diff runs from old to new.
			d := newDiff(base, s)
			h.diff = &d
		default:
			d := newDiff(s, base)
			h.diff = &d
		}
	case actEdit:
		switch {
		case b.readOnly:
			b.sec.note = readOnlyNote
		case s.Destroyed:
			b.sec.note = "version " + strconv.Itoa(s.Version) + " is destroyed"
		case s.Deleted:
			b.sec.note = "version " + strconv.Itoa(s.Version) + " is deleted"
		case h.list.Current > b.sec.s.Version:
			// The save uses the version that the user read as cas, so OpenBao would refuse it.
			b.sec.note = "version " + strconv.Itoa(h.list.Current) + " is current now; open the secret again first"
		default:
			// A read of the history that runs is dropped.
			b.hseq++
			b.sec = b.sec.startEditFrom(s.Data)
		}
	}
	return b
}

// diffRefused gives the note when the version that the user read has no data to compare with, else
// "".
func (b browse) diffRefused() string {
	switch {
	case b.sec.s.Destroyed:
		return "no diff: version " + strconv.Itoa(b.sec.s.Version) + " is destroyed"
	case b.sec.s.Deleted:
		return "no diff: version " + strconv.Itoa(b.sec.s.Version) + " is deleted"
	}
	return ""
}

// diffView is the diff of the older version from against the newer version to; one of them is the
// version that the user read. It has the keys that differ, with the values masked until the user
// shows the values of one key.
//
// Deviation from the web UI: the web UI has no diff. It comes from the design (#1), and the values
// are masked because a value may not show before the user asks for it.
type diffView struct {
	from, to bao.Secret
	keys     []string // the keys that differ, sorted
	shown    []bool
	cursor   int
	top      int
}

// newDiff gives the diff of from against to.
func newDiff(from, to bao.Secret) diffView {
	all := maps.Clone(from.Data)
	if all == nil {
		all = map[string]any{}
	}
	maps.Copy(all, to.Data)
	d := diffView{from: from, to: to}
	for _, k := range slices.Sorted(maps.Keys(all)) {
		a, inFrom := from.Data[k]
		b, inTo := to.Data[k]
		if !inFrom || !inTo || !reflect.DeepEqual(a, b) {
			d.keys = append(d.keys, k)
		}
	}
	d.shown = make([]bool, len(d.keys))
	return d
}

// marker gives "+ " for a key that only to has, "- " for a key that only from has, else "~ ".
func (d diffView) marker(k string) string {
	_, inFrom := d.from.Data[k]
	_, inTo := d.to.Data[k]
	switch {
	case !inFrom:
		return "+ "
	case !inTo:
		return "- "
	}
	return "~ "
}

// lines gives the head and the key list of the diff at width, and the first and last line of the
// cursor key in the key list.
func (d diffView) lines(v secretView, width int) (head, body []string, first, last int) {
	head = wrap(clean(v.mount+"/"+v.path), width)
	head = append(head, wrap("version "+strconv.Itoa(d.from.Version)+" → version "+strconv.Itoa(d.to.Version)+
		" · "+strconv.Itoa(len(d.keys))+" changed", width)...)
	head = append(head, "")
	if len(d.keys) == 0 {
		return append(head, "no differences"), nil, 0, 0
	}
	for i, k := range d.keys {
		if i == d.cursor {
			first = len(body)
		}
		cur := "  "
		if i == d.cursor {
			cur = "> "
		}
		body = append(body, wrap(cur+d.marker(k)+cutMiddle(clean(k), keyMax), width)...)
		if d.shown[i] {
			body = append(body, d.side(d.from, k, width)...)
			body = append(body, d.side(d.to, k, width)...)
		}
		if i == d.cursor {
			last = len(body) - 1
		}
	}
	return head, body, first, last
}

// side gives the lines of the value of k in version s, under the key: none when s does not have
// k.
func (d diffView) side(s bao.Secret, k string, width int) []string {
	val, ok := s.Data[k]
	if !ok {
		return nil
	}
	label := "version " + strconv.Itoa(s.Version) + ":"
	text, err := valueText(val)
	if err != nil {
		text = "cannot show this value"
	}
	text = cleanValue(text)
	var out []string
	if !strings.Contains(text, "\n") {
		for _, w := range wrap(label+" "+text, width-len(valueIndent)) {
			out = append(out, valueIndent+w)
		}
		return out
	}
	out = append(out, valueIndent+label)
	for l := range strings.SplitSeq(text, "\n") {
		for _, w := range wrap(l, width-len(valueIndent)-2) {
			out = append(out, valueIndent+"  "+w)
		}
	}
	return out
}

// scroll moves top so that the cursor row is visible in a panel of width × height.
func (h history) scroll(v secretView, width, height int) history {
	if h.diff != nil {
		d := *h.diff
		head, body, first, last := d.lines(v, width)
		d.top = fit(d.top, first, last, max(height-len(head), 1), len(body))
		h.diff = &d
		return h
	}
	if h.ver != nil {
		ver := h.ver.scroll(width, height)
		h.ver = &ver
		return h
	}
	head, body := h.lines(v, width)
	h.top = fit(h.top, h.cursor, h.cursor, max(height-len(head), 1), len(body))
	return h
}

// view renders the history in width × height.
func (h history) view(v secretView, width, height int) string {
	var head, body []string
	var top, rows int
	switch {
	case h.diff != nil:
		var first, last int
		head, body, first, last = h.diff.lines(v, width)
		rows = max(height-len(head), 1)
		top = fit(h.diff.top, first, last, rows, len(body))
	case h.ver != nil:
		return h.ver.view(width, height)
	default:
		head, body = h.lines(v, width)
		rows = max(height-len(head), 1)
		top = fit(h.top, h.cursor, h.cursor, rows, len(body))
	}
	body = body[min(top, len(body)):]
	out := append(head, body[:min(rows, len(body))]...)
	return strings.Join(out[:min(height, len(out))], "\n")
}

// lines gives the head and the rows of the version list at width. Each row is one line.
func (h history) lines(v secretView, width int) (head, body []string) {
	head = append(wrap(clean(v.mount+"/"+v.path), width), "version history")
	switch {
	case h.loading:
		return append(head, "", "loading…"), nil
	case h.errText != "":
		return append(head, append([]string{""}, wrap(h.errText, width)...)...), nil
	case h.pending > 0:
		head = append(head, "loading version "+strconv.Itoa(h.pending)+"…")
	case h.readErr != "":
		head = append(head, wrap(h.readErr, width)...)
	}
	head = append(head, "")
	if len(h.list.Versions) == 0 {
		return append(head, "no versions"), nil
	}
	names := make([]string, len(h.list.Versions))
	states := make([]string, len(h.list.Versions))
	nameW, stateW := 0, 0
	for i, r := range h.list.Versions {
		names[i] = "version " + strconv.Itoa(r.Number)
		var s []string
		if r.Number == h.list.Current {
			s = append(s, "current")
		}
		switch {
		case r.Destroyed:
			s = append(s, "destroyed")
		case r.Deleted:
			s = append(s, "deleted")
		}
		states[i] = strings.Join(s, ", ")
		nameW, stateW = max(nameW, len(names[i])), max(stateW, lipgloss.Width(states[i]))
	}
	for i, r := range h.list.Versions {
		cur := "  "
		if i == h.cursor {
			cur = "> "
		}
		line := cur + names[i] + strings.Repeat(" ", nameW-len(names[i])) + "  " + states[i] +
			strings.Repeat(" ", stateW-lipgloss.Width(states[i]))
		if stateW > 0 {
			line += "  "
		}
		body = append(body, cut(line+r.Created.Local().Format(createdFormat), width))
	}
	return head, body
}

// bindings gives the help list of the history.
func (h history) bindings(all bool) []key.Binding {
	switch {
	case h.diff != nil:
		return pick(all, diffShortHelp, diffFullHelp)
	case h.ver != nil && (h.ver.s.Deleted || h.ver.s.Destroyed):
		return pick(all, noKeysShortHelp, oldGoneFullHelp)
	case h.ver != nil && !h.ver.hasKeys():
		return pick(all, noKeysShortHelp, noKeysFullHelp)
	case h.ver != nil:
		return pick(all, oldVersionShortHelp, oldVersionFullHelp)
	}
	return pick(all, versionsShortHelp, versionsFullHelp)
}

// pick gives full when all is true, else short.
func pick(all bool, short, full []key.Binding) []key.Binding {
	if all {
		return full
	}
	return short
}
