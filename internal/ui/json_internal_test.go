package ui

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestParseJSONObjectError(t *testing.T) {
	tests := []struct {
		name, text string
		want       string
	}{
		{"bad character on line 2", "{\n  \"a\": VAL-SECRET\n}", "not valid JSON at line 2, column 8"},
		{"rune columns", "{\"æø\": x}", "not valid JSON at line 1, column 8"},
		{"no end", "{\n  \"a\": \"VAL-SECRET\"", "not valid JSON at line 2, column 20"},
		{"text after the object", "{}\n  VAL-SECRET", "not valid JSON at line 2, column 3"},
		{"second object", "{\"a\": \"1\"}\n{\"b\": \"2\"}", "not valid JSON at line 2, column 1"},
		{"number after the object", "{} 5", "not valid JSON at line 1, column 4"},
		{"string after the object", "{}\n\"VAL-SECRET\"", "not valid JSON at line 2, column 1"},
		{"empty", "", "not valid JSON at line 1, column 1"},
		{"array", `["VAL-SECRET"]`, "the JSON is not an object"},
		{"string", `"VAL-SECRET"`, "the JSON is not an object"},
		{"null", "null", "the JSON is not an object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseJSONObject(tt.text)
			var je jsonError
			if !errors.As(err, &je) {
				t.Fatalf("the error is %T; want jsonError", err)
			}
			if got := err.Error(); got != tt.want {
				t.Errorf("the error is %q; want %q", got, tt.want)
			}
			if strings.Contains(err.Error(), "VAL") {
				t.Error("the error has a part of the text")
			}
		})
	}
}

func TestParseJSONObject(t *testing.T) {
	obj, err := parseJSONObject(`{"n": 12345678901234567890, "a": 1, "a": 2}`)
	if err != nil {
		t.Fatal("a valid object gave an error")
	}
	if obj["n"] != json.Number("12345678901234567890") {
		t.Error("the big number is not exact")
	}
	if obj["a"] != json.Number("2") {
		t.Error("the last duplicate key does not win")
	}
}

// stageText starts edit mode on data, opens the JSON editor, replaces its text with text and stages
// it.
func stageText(t *testing.T, data map[string]any, text string) secretView {
	t.Helper()
	v := send(t, viewOf(data).startEdit(), press("J"))
	if !v.editorOpen() || !v.ed.whole {
		t.Fatal("J did not open the JSON editor")
	}
	e := *v.ed
	e.area.SetValue(text)
	v.ed = &e
	return send(t, v, ctrl('d'))
}

func TestStageJSONKeepsUnchangedValues(t *testing.T) {
	data := map[string]any{
		"num": json.Number("3.50"),
		"obj": map[string]any{"b": json.Number("1"), "a": "VAL-A"},
		"str": "VAL-S",
		"del": "VAL-D",
	}
	// obj has its keys in another order and the number has the same text: no change.
	v := stageText(t, data, `{"num": 3.50, "obj": {"a": "VAL-A", "b": 1}, "str": "VAL-NEW", "add": true}`)
	if v.editorOpen() {
		t.Fatal("ctrl+d did not close the JSON editor")
	}
	if want := []string{"add", "del", "str"}; !reflect.DeepEqual(v.stagedKeys(), want) {
		t.Errorf("staged keys %v; want %v", v.stagedKeys(), want)
	}
	if !reflect.DeepEqual(v.staged["obj"], data["obj"]) || v.staged["num"] != data["num"] {
		t.Error("an unchanged value changed")
	}
	if !v.deleted("del") || !v.added("add") || v.staged["str"] != "VAL-NEW" {
		t.Error("the marks are not deleted, added and changed")
	}
	if want := []string{"add", "del", "num", "obj", "str"}; !reflect.DeepEqual(v.keys, want) {
		t.Errorf("key list %v; want %v", v.keys, want)
	}
}

func TestStageJSONNumberText(t *testing.T) {
	// 3.5 is not the text 3.50: the user changed it.
	v := stageText(t, map[string]any{"num": json.Number("3.50")}, `{"num": 3.5}`)
	if v.staged["num"] != json.Number("3.5") {
		t.Error("the changed number is not staged")
	}
}

func TestStageJSONInvalidKeepsEditor(t *testing.T) {
	data := map[string]any{"k": "VAL-K"}
	v := stageText(t, data, `{"k": VAL-K}`)
	if !v.editorOpen() {
		t.Fatal("ctrl+d closed the editor on invalid JSON")
	}
	if v.ed.errText != "not valid JSON at line 1, column 7" {
		t.Errorf("message %q", v.ed.errText)
	}
	if !reflect.DeepEqual(v.staged, data) {
		t.Error("invalid JSON changed staged")
	}
	if got := v.changedKeys(); !reflect.DeepEqual(got, []string{"the JSON text"}) {
		t.Errorf("changedKeys %v", got)
	}
	// A key clears the message; esc closes the editor and keeps staged.
	v = send(t, v, press("x"))
	if v.ed.errText != "" {
		t.Error("a key did not clear the message")
	}
	v = send(t, v, tea.KeyPressMsg{Code: tea.KeyEscape})
	if v.editorOpen() || len(v.stagedKeys()) != 0 {
		t.Error("esc did not cancel the JSON edit")
	}
}

func TestOpenJSONRefusesReplacementChar(t *testing.T) {
	v := send(t, viewOf(map[string]any{"k": "a�b"}).startEdit(), press("J"))
	if v.editorOpen() {
		t.Fatal("J opened the JSON editor on a value with U+FFFD")
	}
	if v.note != "cannot edit as JSON: the editor would change characters in it" {
		t.Errorf("note %q", v.note)
	}
}

func TestOpenJSONEscapesControlCharacters(t *testing.T) {
	v := send(t, viewOf(map[string]any{"k": "a\tb\x1b"}).startEdit(), press("J"))
	if !v.editorOpen() {
		t.Fatal("J did not open the JSON editor")
	}
	// The unchanged text stages nothing.
	v = send(t, v, ctrl('d'))
	if v.editorOpen() || len(v.stagedKeys()) != 0 {
		t.Error("the unchanged JSON text staged a change")
	}
}

func TestStageJSONRestoresDeletedKey(t *testing.T) {
	data := map[string]any{"f": 1.5, "k": "VAL-K"}
	v := send(t, viewOf(data).startEdit(), press("d"))
	if !v.deleted("f") {
		t.Fatal("d did not delete f")
	}
	v = send(t, v, press("J"))
	e := *v.ed
	e.area.SetValue(`{"f": 1.5, "k": "VAL-K"}`)
	v.ed = &e
	v = send(t, v, ctrl('d'))
	if len(v.stagedKeys()) != 0 || v.staged["f"] != 1.5 {
		t.Error("the deleted key did not come back with the value that was read")
	}
}
