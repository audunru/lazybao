package hints

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// marker is in each bad file: no error text may hold it.
const marker = "HINT-CONTENT-7731"

func writeFile(t *testing.T, content string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "hints.json")
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestLoadValid(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          map[string]string
	}{
		{
			"one", `{"secret/app/production": "Restart the app: <command>"}`,
			map[string]string{"secret/app/production": "Restart the app: <command>"}, //nolint:gosec // G101: test data, not a credential.
		},
		{
			"multi-line text", `{"secret/a": "line 1\nline 2", "team/kv/b": ""}`,
			map[string]string{"secret/a": "line 1\nline 2", "team/kv/b": ""}, //nolint:gosec // G101: test data, not a credential.
		},
		{"empty object", `{}`, map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Load(writeFile(t, tc.content))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("Load = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoadInvalid(t *testing.T) {
	for _, tc := range []struct {
		name, content, want string
	}{
		{"syntax", "{\n  \"secret/a\": \"" + marker + "\",\n  \"secret/b\": x\n}", "is not valid JSON: line 3, column 15"},
		{"trailing comma", "{\"secret/a\": \"" + marker + "\",}", "is not valid JSON: line 1, column 34"},
		{"not a text", "{\n  \"" + marker + "\": 1\n}", "is not valid: line 2, column 24: it must be an object with a text for each path"},
		{"nested object", `{"` + marker + `": {"a": "b"}}`, "is not valid: line 1, column 23: it must be an object"},
		{"array", `["` + marker + `"]`, "is not valid: line 1, column 1: it must be an object"},
		{"null", "null", "is not valid: it must be an object"},
		{"empty", "", "is not valid JSON: line 1, column 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := writeFile(t, tc.content)
			_, err := Load(name)
			if err == nil {
				t.Fatal("Load: no error")
			}
			msg := err.Error()
			if !strings.Contains(msg, `"`+name+`"`) {
				t.Errorf("error %q does not name the file", msg)
			}
			if !strings.Contains(msg, tc.want) {
				t.Errorf("error %q, want it to contain %q", msg, tc.want)
			}
			if strings.Contains(msg, marker) {
				t.Errorf("error %q holds content of the file", msg)
			}
		})
	}
}

func TestLoadMissing(t *testing.T) {
	name := filepath.Join(t.TempDir(), "nope.json")
	_, err := Load(name)
	if err == nil {
		t.Fatal("Load: no error")
	}
	if want := `cannot read the hint file "` + name + `": it does not exist`; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

func TestLoadDirectory(t *testing.T) {
	dir := t.TempDir()
	_, err := Load(dir)
	if err == nil {
		t.Fatal("Load: no error")
	}
	if want := `cannot read the hint file "` + dir + `"`; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}
