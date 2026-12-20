package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// focus says which panel gets the keys.
type focus int

const (
	treeFocus focus = iota // the tree on the left
	keysFocus              // the keys of the secret on the right
)

// readMsg is the result of Read. gen is the login, seq the read number of browse. check is true
// for the check read after a new login with staged changes.
type readMsg struct {
	gen, seq int
	s        bao.Secret
	err      error
	check    bool
}

// keyMax is the most cells that the key column takes. A longer key name is cut in the middle.
const keyMax = 24

// valueIndent is the indent of a value that goes on the lines under its key.
const valueIndent = "      "

// secretView is the right panel in key focus: the current version of one secret.
type secretView struct {
	mount, path string
	loading     bool
	errText     string // the text of a failed read
	s           bao.Secret
	keys        []string // the keys of s.Data, sorted
	shown       []bool   // shown[i] is true when the value of keys[i] is shown
	cursor      int
	top         int // the first visible line of the key list
	// idleAt is when the shown values hide: HideAfter after the last key. waiting is true while
	// the one idle timer of this view waits.
	idleAt  time.Time
	waiting bool
	note    string // the help line after y, until the next key
	// editing is true in edit mode. staged is the data that a save writes. readOnly blocks e.
	editing  bool
	staged   map[string]any
	readOnly bool
	ed       *editor // the open editor of a value; nil when it is closed
	ask      askKind // the open question; askNone when no question shows
	// isNew is true for a new path (n in the tree) until its first save: it has no version, and a
	// save uses cas 0.
	isNew bool
	// saving is true while the write of the staged data runs. saveErr is the text of a failed
	// save.
	saving  bool
	saveErr string
	// hist is the open version history; nil when it is closed. current is the current version in
	// the view of a version from the history; else 0.
	hist    *history
	current int
	// vask is the open question of a version action; nil when none shows. acting is true while a
	// version action runs.
	vask   *verAsk
	acting bool
	// at is the key name that the cursor goes to when the secret loads: the first matching key
	// of a search hit. "" puts the cursor on the first key.
	at string
}

// newSecretView is the view of mount/path while it loads.
func newSecretView(mount, path string) secretView {
	return secretView{mount: mount, path: path, loading: true}
}

// loaded gives the view with the result of the read. All values are hidden.
func (v secretView) loaded(s bao.Secret, err error) secretView {
	v.loading = false
	if err != nil {
		v.errText = readError(err)
		return v
	}
	v.s = s
	v.keys = make([]string, 0, len(s.Data))
	for k := range s.Data {
		v.keys = append(v.keys, k)
	}
	slices.Sort(v.keys)
	v.shown = make([]bool, len(v.keys))
	if i := slices.Index(v.keys, v.at); v.at != "" && i >= 0 {
		v.cursor = i
	}
	return v
}

// key handles a key in key focus. Back and quit are handled by browse and the model.
func (v secretView) key(msg tea.KeyPressMsg) (secretView, tea.Cmd) {
	v.note = ""
	if v.ed != nil {
		return v.editorKey(msg)
	}
	if v.editing {
		var done bool
		if v, done = v.editKey(msg); done {
			return v, nil
		}
	} else if key.Matches(msg, keyEdit) {
		return v.edit(), nil
	}
	if len(v.keys) == 0 || !v.editing && (v.s.Deleted || v.s.Destroyed) {
		return v, nil
	}
	switch {
	case key.Matches(msg, keyDown):
		v.cursor = min(v.cursor+1, len(v.keys)-1)
	case key.Matches(msg, keyUp):
		v.cursor = max(v.cursor-1, 0)
	case key.Matches(msg, keyShow):
		v.shown = slices.Clone(v.shown)
		v.shown[v.cursor] = !v.shown[v.cursor]
	case key.Matches(msg, keyShowAll):
		// When a value is hidden, show all; else hide all.
		all := slices.Contains(v.shown, false)
		v.shown = make([]bool, len(v.keys))
		for i := range v.shown {
			v.shown[i] = all
		}
	case key.Matches(msg, keyCopy):
		// Copy works on a hidden value and does not show it. The text is raw: OSC 52 is base64.
		k := cutMiddle(clean(v.keys[v.cursor]), keyMax)
		text, err := valueText(v.valueOf(v.keys[v.cursor]))
		if err != nil {
			v.note = "cannot copy " + k
			return v, nil
		}
		// The terminal can ignore OSC 52 (tmux with its default set-clipboard, macOS Terminal),
		// and lazybao cannot know it. So the note does not say that the copy worked.
		v.note = "sent " + k + " to the clipboard; lazybao does not clear it"
		return v, tea.SetClipboard(text)
	}
	return v, nil
}

// anyShown reports whether a value is shown, also in the history.
func (v secretView) anyShown() bool {
	return slices.Contains(v.shown, true) || v.hist != nil && v.hist.anyShown()
}

// hideAll gives the view with all values hidden, also in the history.
func (v secretView) hideAll() secretView {
	v.shown = make([]bool, len(v.keys))
	if v.hist != nil {
		h := v.hist.hideAll()
		v.hist = &h
	}
	return v
}

// isEmpty reports whether the view shows a secret without keys: e starts edit mode, and n adds a
// key there.
func (v secretView) isEmpty() bool {
	return !v.loading && v.errText == "" && !v.s.Destroyed && !v.s.Deleted && len(v.keys) == 0
}

// hasKeys reports whether the view has keys to move in, show and copy.
func (v secretView) hasKeys() bool {
	return !v.loading && v.errText == "" && !v.s.Destroyed && !v.s.Deleted && len(v.keys) > 0
}

// scroll moves top so that the cursor key is visible in a panel of width × height.
func (v secretView) scroll(width, height int) secretView {
	if v.hist != nil {
		h := v.hist.scroll(v, width, height)
		v.hist = &h
		return v
	}
	head, body, first, last := v.lines(width)
	v.top = fit(v.top, first, last, max(height-len(head), 1), len(body))
	return v
}

// view renders the inside of the right panel in width × height.
func (v secretView) view(width, height int) string {
	if v.vask != nil {
		return v.vaskView(width, height)
	}
	if v.hist != nil {
		return v.hist.view(v, width, height)
	}
	head, body, first, last := v.lines(width)
	switch {
	case v.ask != askNone:
		// The question takes the place of the key list, also of an open editor.
		body, first, last = v.askLines(width), 0, 0
	case v.ed != nil:
		// The editor takes the place of the key list.
		body, first, last = v.editorLines(width), 0, 0
	}
	h := max(height-len(head), 1)
	top := fit(v.top, first, last, h, len(body))
	body = body[min(top, len(body)):]
	out := append(head, body[:min(h, len(body))]...)
	return strings.Join(out[:min(height, len(out))], "\n")
}

// fit gives the first visible line of a list of n lines in a window of h lines, so that the lines
// first to last are visible. When they do not fit, first wins.
func fit(top, first, last, h, n int) int {
	top = min(top, max(n-h, 0))
	top = max(top, last-h+1)
	return max(min(top, first), 0)
}

// lines gives the lines of the panel at width: the head (path, version and messages), the key
// list, and the first and last line of the cursor key in the key list. The head does not scroll.
func (v secretView) lines(width int) (head, body []string, first, last int) {
	head = wrap(clean(v.mount+"/"+v.path), width)
	if v.current > 0 {
		head = append(head, "version history · the current version is "+strconv.Itoa(v.current))
	}
	version := "version " + strconv.Itoa(v.s.Version)
	if v.isNew {
		version = "new secret"
	}
	switch {
	case v.loading:
		return append(head, "", "loading…"), nil, 0, 0
	case v.errText != "":
		return append(head, append([]string{""}, wrap(v.errText, width)...)...), nil, 0, 0
	// Edit mode on a deleted or destroyed version is a new version from an old one: it shows the
	// staged keys.
	case v.s.Destroyed && !v.editing:
		return append(head, wrap(version+" is destroyed", width)...), nil, 0, 0
	case v.s.Deleted && !v.editing:
		return append(head, wrap(version+" is deleted", width)...), nil, 0, 0
	}
	if v.editing {
		version += " · edit · " + strconv.Itoa(len(v.stagedKeys())) + " staged"
	}
	head = append(head, wrap(version, width)...)
	if v.saving {
		head = append(head, "saving…")
	}
	if v.saveErr != "" {
		head = append(head, wrap(v.saveErr, width)...)
	}
	head = append(head, "")
	if len(v.keys) == 0 {
		return append(head, "no keys"), nil, 0, 0
	}
	names := make([]string, len(v.keys))
	col := 0
	for i, k := range v.keys {
		names[i] = cutMiddle(clean(k), keyMax)
		col = max(col, lipgloss.Width(names[i]))
	}
	for i, name := range names {
		if i == v.cursor {
			first = len(body)
		}
		cur := "  "
		if i == v.cursor {
			cur = "> "
		}
		if v.editing {
			cur += v.marker(i)
		}
		line := cur + name
		val, below := v.value(i)
		if !below {
			line += strings.Repeat(" ", col-lipgloss.Width(name)) + "  " + val
		}
		body = append(body, wrap(line, width)...)
		if below {
			for l := range strings.SplitSeq(val, "\n") {
				for _, w := range wrap(l, width-len(valueIndent)) {
					body = append(body, valueIndent+w)
				}
			}
		}
		if i == v.cursor {
			last = len(body) - 1
		}
	}
	return head, body, first, last
}

// value gives the text of the value of keys[i] as the panel shows it, and whether it goes on the
// lines under the key: a shown value with more than one line.
//
// Deviation from the web UI: the web UI shows a secret with a value that is not a string only in
// its JSON view. Here each key keeps its own row, with that value as indented JSON, because the
// mask is per key: no value shows before the user shows it.
func (v secretView) value(i int) (text string, below bool) {
	if !v.shown[i] {
		return mask, false
	}
	raw, err := valueText(v.valueOf(v.keys[i]))
	if err != nil {
		return "cannot show this value", false
	}
	text = cleanValue(raw)
	return text, strings.Contains(text, "\n")
}

// wrap breaks s into lines of at most width cells. It gives one line for an empty s.
func wrap(s string, width int) []string {
	width = max(width, 1)
	var out []string
	var b strings.Builder
	n := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if n+w > width && n > 0 {
			out = append(out, b.String())
			b.Reset()
			n = 0
		}
		b.WriteRune(r)
		n += w
	}
	return append(out, b.String())
}

// wrapWords breaks the text s into lines of at most width cells at spaces, so that the words of a
// question stay whole. A word wider than width is broken as wrap breaks it. Spaces between words
// become one space. It gives one line for an empty s.
func wrapWords(s string, width int) []string {
	width = max(width, 1)
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			out = append(out, line)
		}
		parts := wrap(word, width)
		out = append(out, parts[:len(parts)-1]...)
		line = parts[len(parts)-1]
	}
	return append(out, line)
}

// cutMiddle shortens s to width cells with "…" in the middle. The start and the end of a long key
// name stay visible, so two keys with the same start still look different.
func cutMiddle(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	runes := []rune(s)
	var head []rune
	used := 0
	for _, r := range runes {
		w := lipgloss.Width(string(r))
		if used+w > width/2 {
			break
		}
		head = append(head, r)
		used += w
	}
	left := width - 1 - used
	i := len(runes)
	for i > len(head) {
		w := lipgloss.Width(string(runes[i-1]))
		if w > left {
			break
		}
		left -= w
		i--
	}
	return string(head) + "…" + string(runes[i:])
}
