package ui

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
)

// mask stands in for a hidden value.
const mask = "••••••••" //nolint:unused // the secret view uses it (next task)

// cleanValue keeps "\n", turns "\t" into a space, and removes all other control characters.
func cleanValue(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// valueText is the text of v: a string as it is, any other value as JSON with an indent of 2
// spaces. It is not cleaned (copy uses it raw). The error is only for a value that the JSON
// encoder refuses; the caller shows "cannot show this value".
func valueText(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
