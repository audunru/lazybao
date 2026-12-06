package ui

import (
	"encoding/json"
	"testing"
)

func TestCleanValue(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"newline kept", "a\nb", "a\nb"},
		{"tab to space", "a\tb", "a b"},
		{"escape and CR removed", "a\x1b[31mb\r", "a[31mb"},
		{"C1 removed", "x\u0085y", "xy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanValue(tt.in); got != tt.want {
				t.Errorf("cleanValue(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValueText(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want string
	}{
		{"string", "s", "s"},
		{"empty string", "", ""},
		{"number", json.Number("314159.265358"), "314159.265358"},
		{"bool", true, "true"},
		{"nil", nil, "null"},
		{"list", []any{"a", "b"}, "[\n  \"a\",\n  \"b\"\n]"},
		{"map", map[string]any{"k": "v"}, "{\n  \"k\": \"v\"\n}"},
		{"no HTML escape", map[string]any{"k": "<a&b>"}, "{\n  \"k\": \"<a&b>\"\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := valueText(tt.in)
			if err != nil {
				t.Fatalf("valueText(%v) error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("valueText(%v) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValueTextError(t *testing.T) {
	if _, err := valueText(make(chan int)); err == nil {
		t.Error("valueText(chan) error = nil; want an error")
	}
}
