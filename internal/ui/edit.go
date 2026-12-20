package ui

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// readOnlyNote is the note of e when lazybao runs with --read-only.
const readOnlyNote = "read-only: lazybao was started with --read-only"

// edit handles e in view mode: it starts edit mode, or gives a note that says why it cannot.
func (v secretView) edit() secretView {
	version := "version " + strconv.Itoa(v.s.Version)
	switch {
	case v.readOnly:
		v.note = readOnlyNote
	case v.loading || v.errText != "":
	case v.s.Destroyed:
		v.note = version + " is destroyed"
	case v.s.Deleted:
		v.note = version + " is deleted"
	default:
		return v.startEdit()
	}
	return v
}

// startEdit gives the view in edit mode. staged starts as a shallow copy of s.Data: an edit
// replaces a value in staged and never changes a value in place. It is not nil, also for a secret
// without data, so that a key can be added. All values hide.
func (v secretView) startEdit() secretView {
	v.editing = true
	v.staged = make(map[string]any, len(v.s.Data))
	maps.Copy(v.staged, v.s.Data)
	return v.hideAll()
}

// startEditFrom gives the view in edit mode with data staged, and closes the history: "Create new
// version from" an old version in the web UI, which opens the edit form with its data. s stays the
// version that the user read, so the markers and the save question compare with it, and the save
// uses its version as cas. The secret can be deleted or destroyed: a save makes a new version with
// data.
func (v secretView) startEditFrom(data map[string]any) secretView {
	v.hist = nil
	v = v.startEdit()
	v.staged = make(map[string]any, len(data))
	maps.Copy(v.staged, data)
	v.cursor = 0
	return v.refreshKeys()
}

// stopEdit gives the view in view mode without the staged data. The key list is the keys of s.Data
// again.
func (v secretView) stopEdit() secretView {
	v.editing, v.staged = false, nil
	return v.refreshKeys()
}

// refreshKeys rebuilds the sorted key list: in edit mode the keys of staged and of s.Data, so that
// a deleted key stays in the list; else the keys of s.Data. An added key goes in, and a discard
// takes it out. A shown value stays shown. The cursor stays in the list.
func (v secretView) refreshKeys() secretView {
	shown := map[string]bool{}
	for i, k := range v.keys {
		shown[k] = v.shown[i]
	}
	all := maps.Clone(v.s.Data)
	if v.editing {
		all = maps.Clone(v.staged)
		for k := range v.s.Data {
			all[k] = true
		}
	}
	v.keys = slices.Sorted(maps.Keys(all))
	v.shown = make([]bool, len(v.keys))
	for i, k := range v.keys {
		v.shown[i] = shown[k]
	}
	v.cursor = max(min(v.cursor, len(v.keys)-1), 0)
	return v
}

// stagedKeys gives the sorted keys whose staged value is not the value that was read, and the
// deleted keys.
func (v secretView) stagedKeys() []string {
	var out []string
	for k := range v.staged {
		if v.changed(k) {
			out = append(out, k)
		}
	}
	for k := range v.s.Data {
		if v.deleted(k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// changed reports whether the staged value of k is not the value that was read. An edit back to
// the old value is not a change. A deleted key is changed too: a value can be null, so the
// presence counts, not only the value.
func (v secretView) changed(k string) bool {
	old, ok := v.s.Data[k]
	val, staged := v.staged[k]
	return !ok || !staged || !reflect.DeepEqual(old, val)
}

// deleted reports whether k is a key of the version that was read that edit mode deleted.
func (v secretView) deleted(k string) bool {
	_, read := v.s.Data[k]
	_, staged := v.staged[k]
	return v.editing && read && !staged
}

// toggleDelete deletes the key at the cursor, or undoes the delete of a deleted key: the value
// that was read comes back, also when the key had a staged change before the delete. A key that
// edit mode added goes out of the list: it was never written.
//
// Deviation from the web UI: the web UI removes the row at once, with no undo. Here the delete is
// staged and marked, as change and add are, so that the save question can list it and the user can
// undo it before the save.
func (v secretView) toggleDelete() secretView {
	if len(v.keys) == 0 {
		return v
	}
	k := v.keys[v.cursor]
	// A copy of the view can hold the old map, so the delete makes a new one.
	v.staged = maps.Clone(v.staged)
	if v.deleted(k) {
		v.staged[k] = v.s.Data[k]
	} else {
		delete(v.staged, k)
	}
	v = v.refreshKeys()
	if i := slices.Index(v.keys, k); i >= 0 {
		v.cursor = i
	}
	return v
}

// added reports whether k is a key that edit mode added: it is not in the version that was read.
func (v secretView) added(k string) bool {
	_, ok := v.s.Data[k]
	return !ok
}

// marker gives the edit mode marker of keys[i]: "+ " for an added key, "- " for a deleted key,
// "~ " for a changed key, else 2 spaces.
func (v secretView) marker(i int) string {
	switch k := v.keys[i]; {
	case v.deleted(k):
		return "- "
	case v.added(k):
		return "+ "
	case v.changed(k):
		return "~ "
	}
	return "  "
}

// hasChanges reports whether edit mode has changes that leave or quit would lose: staged values,
// or a changed text in the open editor.
func (v secretView) hasChanges() bool {
	return len(v.stagedKeys()) > 0 || v.ed != nil && (v.ed.added || v.ed.text() != v.ed.start)
}

// valueOf gives the value of k that the key list shows and copies: the staged value in edit mode,
// and the value that was read for a deleted key.
func (v secretView) valueOf(k string) any {
	if val, ok := v.staged[k]; v.editing && ok {
		return val
	}
	return v.s.Data[k]
}

// editKey handles a key in edit mode that view mode does not share. It reports whether it
// handled the key.
//
// Deviation from the web UI: the web UI has an eye per field in edit mode. Here enter opens the
// editor, and the editor shows the value, so there is no per-key show.
func (v secretView) editKey(msg tea.KeyPressMsg) (secretView, bool) {
	switch {
	case key.Matches(msg, keyEnter):
		if len(v.keys) == 0 {
			return v, true
		}
		if k := v.keys[v.cursor]; v.deleted(k) {
			v.note = cutMiddle(clean(k), keyMax) + " is deleted; d to undo"
			return v, true
		}
		return v.openEditor(), true
	case key.Matches(msg, keyDelete):
		return v.toggleDelete(), true
	case key.Matches(msg, keyNew):
		return v.openAdd(), true
	case key.Matches(msg, keyJSON):
		return v.openJSON(), true
	case key.Matches(msg, keySave):
		// On a deleted or destroyed version, a save writes a new version also with no change: it
		// restores the secret from an old version, which can have no keys.
		if len(v.stagedKeys()) == 0 && !v.s.Deleted && !v.s.Destroyed {
			v.note = "nothing to save"
		} else {
			v.ask = askSave
		}
		return v, true
	case key.Matches(msg, keyDiscard):
		if v.hasChanges() {
			v.ask = askDiscard
		} else {
			v = v.stopEdit()
		}
		return v, true
	}
	return v, false
}

// notValidJSON is the message under the text area when its text does not parse.
const notValidJSON = "not valid JSON"

// editor is the open editor of one value. It shows the value in clear text: to open the editor is
// the explicit request for the value. The bubbles models remove the control characters from all
// text that goes in (SetValue, keys and paste), so no control sequence reaches the terminal.
type editor struct {
	key  string          // "" in the editor of the name of a new key and in the JSON editor
	line textinput.Model // the editor of a string with no "\n"
	area textarea.Model  // the editor of every other value, when multi is true
	// json is true for a value that is not a string: its text must parse as JSON.
	multi, json bool
	// newName is true in the editor of the name of a new key: enter checks the name and opens the
	// value editor of the new key. added is true in that value editor.
	newName, added bool
	// whole is true in the JSON editor: the text is the whole staged data as one JSON object.
	whole   bool
	start   string // the text that the editor opened with
	errText string // the message under the editor
}

// text gives the text in the editor.
func (e editor) text() string {
	if e.multi {
		return e.area.Value()
	}
	return e.line.Value()
}

// toArea moves text into a new text area, which gets the keys from now on.
func (e *editor) toArea(text string) {
	a := textarea.New()
	// The default limit of 99 lines blocks enter in a longer value. 0 is no limit.
	a.MaxHeight = 0
	// As in the token field: no ctrl+v, which reads the clipboard with an external program.
	a.KeyMap.Paste.SetEnabled(false)
	a.SetValue(text)
	a.Focus()
	e.area, e.multi = a, true
}

// editorOpen reports whether the editor of a value is open.
func (v secretView) editorOpen() bool { return v.ed != nil }

// openEditor opens the editor of the staged value at the cursor. A string with no "\n" opens a
// text input; a string with "\n" and every other value open a text area. A value that is not a
// string shows as the indented JSON of valueText.
//
// Deviation from the web UI: a value whose text has a control character other than "\n", or
// U+FFFD, opens no editor. The JSON text of a value that is not a string escapes control
// characters, but keeps U+FFFD. The bubbles editors change a tab to spaces and "\r" to "\n", and drop U+FFFD,
// so a save would write a changed value that the save question cannot show.
func (v secretView) openEditor() secretView {
	k := v.keys[v.cursor]
	text, err := valueText(v.staged[k])
	if err != nil {
		v.note = "cannot edit " + cutMiddle(clean(k), keyMax)
		return v
	}
	_, isString := v.staged[k].(string)
	if strings.ContainsFunc(text, editorChanges) {
		v.note = "cannot edit " + cutMiddle(clean(k), keyMax) + ": the editor would change characters in it"
		return v
	}
	e := &editor{key: k, json: !isString}
	if isString && !strings.Contains(text, "\n") {
		e.line = newLine(text)
	} else {
		e.toArea(text)
	}
	e.start = e.text()
	v.ed = e
	return v
}

// openJSON opens the JSON editor: the whole staged data as one JSON object in a text area, with
// sorted keys and an indent of 2 spaces. As the editor of a value, it shows the values in clear
// text. A text with U+FFFD opens no editor, for the reason in openEditor (the JSON text escapes the
// control characters).
//
// Deviations from the web UI: J opens it only in edit mode, as the scope of issue #10. ctrl+d, not
// a toggle, goes back to the key list, and there is no save from the JSON editor: the text area
// gets all letters, s too. The save is s in the key list, after ctrl+d staged the JSON.
func (v secretView) openJSON() secretView {
	text, err := valueText(v.staged)
	if err != nil {
		v.note = "cannot edit as JSON"
		return v
	}
	if strings.ContainsFunc(text, editorChanges) {
		v.note = "cannot edit as JSON: the editor would change characters in it"
		return v
	}
	e := &editor{whole: true}
	e.toArea(text)
	e.start = e.text()
	v.ed = e
	return v
}

// newLine gives a focused one-line input with text.
func newLine(text string) textinput.Model {
	l := textinput.New()
	l.Prompt = "┃ "
	l.KeyMap.Paste.SetEnabled(false)
	l.SetValue(text)
	l.Focus()
	return l
}

// openAdd opens the editor of the name of a new key. A new key has a string value.
//
// Deviation from the web UI: the web UI adds a row with a name field and a value field side by
// side. Here the name comes first and then the value, because the editor shows one field at a
// time.
func (v secretView) openAdd() secretView {
	v.ed = &editor{line: newLine(""), newName: true}
	return v
}

// addName checks the name in the name editor. An empty name or a name that the staged data has
// keeps the editor open with a message. Else the value editor of the new key opens, with an empty
// string.
func (v secretView) addName() secretView {
	e := *v.ed
	name := e.line.Value()
	_, exists := v.staged[name]
	switch {
	case name == "":
		e.errText = "the key name is empty"
	case exists:
		e.errText = "key " + cutMiddle(clean(name), keyMax) + " exists"
	default:
		v.ed = &editor{key: name, line: newLine(""), added: true}
		return v
	}
	v.ed = &e
	return v
}

// editorChanges reports whether the bubbles editors change r: they keep "\n", change "\r" and a
// tab, and drop the other control characters and U+FFFD (internal/runeutil of bubbles).
func editorChanges(r rune) bool {
	return r == utf8.RuneError || r != '\n' && unicode.IsControl(r)
}

// editorKey handles a key while the editor is open. Each change makes a new editor, so that a
// copy of the view keeps its own.
func (v secretView) editorKey(msg tea.KeyPressMsg) (secretView, tea.Cmd) {
	switch {
	case key.Matches(msg, keyCancel):
		v.ed = nil
		return v, nil
	case v.ed.newName && key.Matches(msg, keyEnter):
		return v.addName(), nil
	case !v.ed.multi && key.Matches(msg, keyEnter), v.ed.multi && key.Matches(msg, keyStageArea):
		return v.stage(), nil
	case !v.ed.multi && !v.ed.newName && key.Matches(msg, keyToArea):
		e := *v.ed
		e.toArea(e.line.Value())
		v.ed = &e
		return v, nil
	}
	return v.editorInput(msg)
}

// editorInput gives msg (a key or a paste) to the open editor.
func (v secretView) editorInput(msg tea.Msg) (secretView, tea.Cmd) {
	e := *v.ed
	var cmd tea.Cmd
	if e.multi {
		e.area, cmd = e.area.Update(msg)
	} else {
		e.line, cmd = e.line.Update(msg)
	}
	e.errText = ""
	v.ed = &e
	return v, cmd
}

// stage closes the editor and puts its text in staged: a string as it is, else the parsed JSON.
// Text that does not parse keeps the editor open with a message. Text that did not change keeps
// the value as it is: only a change by the user may change the value (the JSON text of a value
// that is not a string can differ from the value, for example in the order of its keys). A new key
// is staged also with an empty value, and the cursor goes to it.
func (v secretView) stage() secretView {
	e := *v.ed
	text := e.text()
	if text == e.start && !e.added {
		v.ed = nil
		return v
	}
	if e.whole {
		return v.stageJSON(e)
	}
	var val any = text
	if e.json {
		var err error
		if val, err = parseJSONValue(text); err != nil {
			e.errText = notValidJSON
			v.ed = &e
			return v
		}
	}
	// A copy of the view can hold the old map, so the stage makes a new one.
	v.staged = maps.Clone(v.staged)
	v.staged[e.key] = val
	v.ed = nil
	v = v.refreshKeys()
	v.cursor = slices.Index(v.keys, e.key)
	return v
}

// stageJSON puts the object in the text of the JSON editor e in staged. Text that does not parse
// as an object keeps the editor open with a message that has the line and column, never a part of
// the text. A key that the object does not have is deleted. A key whose value has the JSON of its
// staged value keeps that value, so that its type stays (a value that the user did not edit does
// not change). A deleted key compares with the value that was read. A duplicate key: the last one
// wins, as JSON.parse in the web UI.
func (v secretView) stageJSON(e editor) secretView {
	obj, err := parseJSONObject(e.text())
	if err != nil {
		e.errText = err.Error()
		v.ed = &e
		return v
	}
	staged := make(map[string]any, len(obj))
	for k, val := range obj {
		staged[k] = val
		old, ok := v.staged[k]
		if !ok {
			old, ok = v.s.Data[k]
		}
		if ok && sameJSON(old, val) {
			staged[k] = old
		}
	}
	v.staged = staged
	v.ed = nil
	return v.refreshKeys()
}

// sameJSON reports whether parsed, a value from parseJSONValue, is the value old after a JSON
// round trip.
func sameJSON(old, parsed any) bool {
	if s, ok := old.(string); ok {
		return parsed == s
	}
	text, err := valueText(old)
	if err != nil {
		return false
	}
	back, err := parseJSONValue(text)
	return err == nil && reflect.DeepEqual(back, parsed)
}

// jsonError is a JSON text that is not an object. It holds the position, never a part of the
// text: the error of the decoder quotes the character that it refused.
type jsonError struct {
	line, col int  // 1-based; the column counts runes
	notObject bool // the text is valid JSON, but not an object
}

func (e jsonError) Error() string {
	if e.notObject {
		return "the JSON is not an object"
	}
	return notValidJSON + " at line " + strconv.Itoa(e.line) + ", column " + strconv.Itoa(e.col)
}

// at gives the jsonError of the byte at off in s.
func at(s string, off int) jsonError {
	off = max(min(off, len(s)), 0)
	before := s[:off]
	start := strings.LastIndexByte(before, '\n') + 1
	return jsonError{line: strings.Count(before, "\n") + 1, col: utf8.RuneCountInString(before[start:]) + 1}
}

// parseJSONObject parses s as one JSON object, with numbers as json.Number as parseJSONValue. The
// error is a jsonError.
func parseJSONObject(s string) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		var se *json.SyntaxError
		if errors.As(err, &se) {
			// Offset is after the byte that the decoder refused.
			return nil, at(s, int(se.Offset)-1)
		}
		return nil, at(s, len(s))
	}
	// The end of the value: Token reads past the start of the text after it.
	end := int(dec.InputOffset())
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, at(s, len(s)-len(strings.TrimLeft(s[end:], " \t\r\n")))
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, jsonError{notObject: true}
	}
	return obj, nil
}

// parseJSONValue parses s as one JSON value. Numbers stay json.Number, so that their text stays
// exact. Anything but white space after the value is an error.
func parseJSONValue(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the value")
	}
	return v, nil
}

// sized gives the view with the editor fitted to a panel of width × height. The text area takes
// the lines under the head, the line "edit <key>" and the message line.
func (v secretView) sized(width, height int) secretView {
	if v.ed == nil {
		return v
	}
	head, _, _, _ := v.lines(width)
	e := *v.ed
	if e.multi {
		e.area.SetWidth(width)
		e.area.SetHeight(max(height-len(head)-2, 1))
	} else {
		// The cursor at the end of the text takes 1 cell.
		e.line.SetWidth(max(width-lipgloss.Width(e.line.Prompt)-1, 1))
	}
	v.ed = &e
	return v
}

// editorLines gives the lines of the open editor in width: the line "edit <key>", the editor and
// its message.
func (v secretView) editorLines(width int) []string {
	e := v.ed
	title := "edit " + cutMiddle(clean(e.key), keyMax)
	switch {
	case e.whole:
		title = "edit as JSON"
	case e.newName:
		title = "add a key: name"
	case e.added:
		title = "add " + cutMiddle(clean(e.key), keyMax)
	}
	out := []string{cut(title, width)}
	view := e.line.View()
	if e.multi {
		view = e.area.View()
	}
	out = append(out, strings.Split(view, "\n")...)
	if e.errText != "" {
		out = append(out, e.errText)
	}
	return out
}

// askKind is the question that the right panel shows in place of the key list.
type askKind int

const (
	askNone    askKind = iota
	askDiscard         // esc in edit mode: discard the changes and read again
	askLeave           // h or ← in edit mode: discard the changes and go back to the tree
	askQuit            // q or ctrl+c: quit and lose the changes
	askSave            // s: write the staged changes
	askEmpty           // y to askSave when no key is left: write a version with no keys
)

// askResult is the answer to a question.
type askResult int

const (
	answerNo askResult = iota
	answerYes
)

// askLines gives the lines of the open question in width. The save question lists the staged
// keys, never a value.
func (v secretView) askLines(width int) []string {
	switch v.ask {
	case askQuit:
		return wrapWords("Quit and discard the staged changes? y/N", width)
	case askDiscard, askLeave:
		return wrapWords("Discard the staged changes? y/N", width)
	case askSave:
		out := []string{cut("Save version "+strconv.Itoa(v.s.Version+1)+"?", width), ""}
		for _, k := range v.stagedKeys() {
			what := "  changed  "
			switch {
			case v.deleted(k):
				what = "  deleted  "
			case v.added(k):
				what = "  added    "
			}
			out = append(out, cut(what+cutMiddle(clean(k), keyMax), width))
		}
		return out
	case askEmpty:
		return wrapWords("Version "+strconv.Itoa(v.s.Version+1)+" will have no keys. Save it? y/N", width)
	}
	return nil
}

// answer closes the open question with the answer msg. y is yes, and in the quit question a second
// ctrl+c is yes too. Every other key is no.
func (v secretView) answer(msg tea.KeyPressMsg) (secretView, askResult) {
	k := v.ask
	v.ask = askNone
	if key.Matches(msg, keyYes) || k == askQuit && key.Matches(msg, keyCtrlC) {
		return v, answerYes
	}
	return v, answerNo
}

// writeMsg is the result of Write. save is the save number of browse. It is not keyed by the
// login: a save that ends during a new login still gives its result.
type writeMsg struct {
	save    int
	version int
	err     error
}

// recheckMsg asks the model to check the token after a Denied save or version action. A dead token
// goes to the login screen; with a live token nothing more happens.
type recheckMsg struct{}

// saved gives the view with the result of the save. On success the staged data is the data of
// the new version, edit mode ends and all values hide, and an open question closes: there are no
// changes to ask about. No read follows: the server has what was sent. On an error the staged
// changes and edit mode stay.
func (v secretView) saved(version int, err error) secretView {
	v.saving = false
	if err != nil {
		v.saveErr = saveError(err, v.s.Version)
		return v
	}
	v.s.Data, v.s.Version, v.saveErr, v.ask, v.isNew = v.staged, version, "", askNone, false
	// A save of a new version from an old one can follow a deleted or destroyed version.
	v.s.Deleted, v.s.Destroyed = false, false
	v.note = "saved version " + strconv.Itoa(version)
	return v.stopEdit().hideAll()
}

// checked gives the view with the result of the check read after a new login. The check read
// comes after a save that ran (browse.checkAfterSave). Without an edit, it loads the secret as a
// read does, so that a later edit starts from the latest version; the note stays, and a network or
// server error keeps the view. In edit mode it does not call
// loaded: the staged data and the version that the user read stay, so that a save uses the cas of
// that version. A newer version gives a note. A 404 is no token problem (somebody deleted the
// secret): the changes stay, so that the user can copy them, and a note says that a save will be
// refused. For a new path it is the other way: a 404 is as expected, and a secret at the path gives
// the note. Denied ends edit mode, and the changes go: the new token may not see them. Other errors
// keep the view: the save shows the error if it stays.
func (v secretView) checked(s bao.Secret, err error) secretView {
	var be *bao.Error
	switch {
	case !v.editing:
		// A network or server error keeps the view that the user has. The note stays: it can be
		// the note of a save that ran across the login.
		if err != nil && (!errors.As(err, &be) || be.Kind != bao.Denied && be.Status != 404) {
			return v
		}
		n := newSecretView(v.mount, v.path).loaded(s, err)
		// A version action that runs, or its question, stays: its result or its answer comes later.
		n.readOnly, n.note, n.vask, n.acting = v.readOnly, v.note, v.vask, v.acting
		// A history that the user opened after the new login stays open. Its diff and its new
		// version compare with the version of this read.
		if err == nil {
			n.hist = v.hist
		}
		return n
	case v.isNew && err == nil:
		v.note = "a secret exists at this path now; a save will be refused"
	case v.isNew && errors.As(err, &be) && be.Status == 404:
	case err == nil && s.Version > v.s.Version:
		v.note = "version " + strconv.Itoa(s.Version) + " is the latest; a save will be refused"
	case errors.As(err, &be) && be.Status == 404:
		v.note = "no secret at this path now; a save will be refused"
	case errors.As(err, &be) && be.Kind == bao.Denied:
		lost := v.changedKeys()
		n := newSecretView(v.mount, v.path).loaded(bao.Secret{}, err)
		n.readOnly = v.readOnly
		if len(lost) > 0 {
			n.errText = "The new token cannot read this secret. The staged changes for " +
				strings.Join(lost, ", ") + " were lost."
		}
		return n
	}
	return v
}

// changedKeys gives the names of the changed keys, for a message: the staged keys and the key of
// the open editor when its text changed.
func (v secretView) changedKeys() []string {
	keys := v.stagedKeys()
	if v.ed != nil && !v.ed.whole && (v.ed.added || !v.ed.newName && v.ed.text() != v.ed.start) && !slices.Contains(keys, v.ed.key) {
		keys = append(keys, v.ed.key)
		slices.Sort(keys)
	}
	for i, k := range keys {
		keys[i] = cutMiddle(clean(k), keyMax)
	}
	if v.ed != nil && v.ed.whole && v.ed.text() != v.ed.start {
		// The JSON editor has no key: its text can change many keys.
		keys = append(keys, "the JSON text")
	}
	return keys
}
