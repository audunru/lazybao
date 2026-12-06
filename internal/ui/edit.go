package ui

import (
	"maps"
	"reflect"
	"slices"
	"strconv"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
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
	case len(v.keys) == 0:
		v.note = "no keys to edit"
	default:
		return v.startEdit()
	}
	return v
}

// startEdit gives the view in edit mode. staged starts as a shallow copy of s.Data: an edit
// replaces a value in staged and never changes a value in place. All values hide.
func (v secretView) startEdit() secretView {
	v.editing = true
	v.staged = maps.Clone(v.s.Data)
	return v.hideAll()
}

// stopEdit gives the view in view mode without the staged data.
func (v secretView) stopEdit() secretView {
	v.editing, v.staged = false, nil
	return v
}

// stagedKeys gives the sorted keys whose staged value is not the value that was read.
func (v secretView) stagedKeys() []string {
	var out []string
	for k := range v.staged {
		if v.changed(k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// changed reports whether the staged value of k is not the value that was read. An edit back to
// the old value is not a change.
func (v secretView) changed(k string) bool {
	old, ok := v.s.Data[k]
	return !ok || !reflect.DeepEqual(old, v.staged[k])
}

// marker gives the edit mode marker of keys[i]: "~ " for a staged key, else 2 spaces.
func (v secretView) marker(i int) string {
	if v.changed(v.keys[i]) {
		return "~ "
	}
	return "  "
}

// hasChanges reports whether edit mode has changes that leave or quit would lose.
func (v secretView) hasChanges() bool {
	return len(v.stagedKeys()) > 0
}

// data gives the values that the key list shows and copies: the staged values in edit mode.
func (v secretView) data() map[string]any {
	if v.editing {
		return v.staged
	}
	return v.s.Data
}

// editKey handles a key in edit mode that view mode does not share. It reports whether it
// handled the key.
//
// Deviation from the web UI: the web UI has an eye per field in edit mode. Here enter opens the
// editor, and the editor shows the value, so there is no per-key show.
func (v secretView) editKey(msg tea.KeyPressMsg) (secretView, bool) {
	switch {
	case key.Matches(msg, keyEnter):
		return v, true
	case key.Matches(msg, keyDiscard):
		if !v.hasChanges() {
			v = v.stopEdit()
		}
		return v, true
	}
	return v, false
}
