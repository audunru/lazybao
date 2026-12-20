package ui

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

func press(s string) tea.KeyPressMsg {
	if s == "enter" {
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
}

func viewOf(data map[string]any) secretView {
	return newSecretView("secret", "p").loaded(bao.Secret{Version: 1, Data: data}, nil)
}

func TestCopyCommand(t *testing.T) {
	tests := []struct {
		name string
		data map[string]any
		want string
	}{
		{"string is raw", map[string]any{"a": "x\x1b"}, "x\x1b"},
		{"object is JSON", map[string]any{"o": map[string]any{"k": "v"}}, "{\n  \"k\": \"v\"\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cmd := viewOf(tt.data).key(press("y"))
			if cmd == nil {
				t.Fatal("y gave no command")
			}
			if !reflect.DeepEqual(cmd(), tea.SetClipboard(tt.want)()) {
				t.Error("y did not copy the expected text")
			}
		})
	}
}

func TestCopyHelpLineAndUnencodable(t *testing.T) {
	v, _ := viewOf(map[string]any{"a": "x"}).key(press("y"))
	if got := v.note; got != "sent a to the clipboard; lazybao does not clear it" {
		t.Errorf("note = %q", got)
	}
	v, _ = v.key(press("j"))
	if got := v.note; got == "sent a to the clipboard; lazybao does not clear it" {
		t.Error("the copy note stays after the next key")
	}
	v, cmd := viewOf(map[string]any{"a": make(chan int)}).key(press("y"))
	if cmd != nil {
		t.Error("an unencodable value gave a command")
	}
	if got := v.note; got != "cannot copy a" {
		t.Errorf("note = %q", got)
	}
}

func TestNoCopyUnlessY(t *testing.T) {
	clip := reflect.TypeOf(tea.SetClipboard("")())
	for _, k := range []string{"enter", "a", "j", "k"} {
		_, cmd := viewOf(map[string]any{"a": "x", "b": "y"}).key(press(k))
		if cmd != nil && reflect.TypeOf(cmd()) == clip {
			t.Errorf("key %q copied", k)
		}
	}
}

func TestNoCopyWithoutValue(t *testing.T) {
	for name, s := range map[string]bao.Secret{
		"deleted":   {Deleted: true, Data: map[string]any{"a": "x"}},
		"destroyed": {Destroyed: true},
		"empty":     {},
	} {
		_, cmd := newSecretView("m", "p").loaded(s, nil).key(press("y"))
		if cmd != nil {
			t.Errorf("%s: y gave a command", name)
		}
	}
	_, cmd := newSecretView("m", "p").key(press("y"))
	if cmd != nil {
		t.Error("loading: y gave a command")
	}
}

func TestCutMiddle(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"short", 24, "short"},
		{"database_connection_password_primary", 24, "database_con…ord_primary"},
		{"abcdef", 5, "ab…ef"},
		{"日本語の長いキー", 7, "日…キー"},
	}
	for _, tt := range tests {
		if got := cutMiddle(tt.in, tt.width); got != tt.want {
			t.Errorf("cutMiddle(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

func TestWrapWords(t *testing.T) {
	cases := []struct {
		s     string
		width int
		want  []string
	}{
		{
			"Delete version 3? It can be undeleted later. y/N", 20,
			[]string{"Delete version 3? It", "can be undeleted", "later. y/N"},
		},
		{"Undelete version 3? y/N", 45, []string{"Undelete version 3? y/N"}},
		// A word wider than width is broken as wrap breaks it.
		{
			"Type secret/app/database and press enter", 10,
			[]string{"Type", "secret/app", "/database", "and press", "enter"},
		},
		{"", 10, []string{""}},
	}
	for _, c := range cases {
		if got := wrapWords(c.s, c.width); !reflect.DeepEqual(got, c.want) {
			t.Errorf("wrapWords(%q, %d) = %q; want %q", c.s, c.width, got, c.want)
		}
	}
}
