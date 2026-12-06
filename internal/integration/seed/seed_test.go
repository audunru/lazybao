package seed

import (
	"fmt"
	"strings"
	"testing"
)

// TestSecretsShape checks the seed. Its messages never contain a seed value: the test also runs in
// make integration, and the leak scan reads its output.
func TestSecretsShape(t *testing.T) {
	want := map[string]int{
		"lazybao-test/app/db":           1,
		"lazybao-test/app/api/keys":     1,
		"lazybao-test/app/api/v2/token": 1,
		"lazybao-test/app/versioned":    3,
		"lazybao-test/app/types":        1,
		"lazybao-test/other/config":     1,
	}
	got := map[string]Secret{}
	for _, s := range Secrets() {
		got[s.Path] = s
	}
	if len(got) != len(want) {
		t.Fatalf("Secrets() has %d paths, want %d", len(got), len(want))
	}
	for path, n := range want {
		s, ok := got[path]
		if !ok {
			t.Errorf("missing path %s", path)
			continue
		}
		if len(s.Versions) != n {
			t.Errorf("%s has %d versions, want %d", path, len(s.Versions), n)
		}
	}

	v := got["lazybao-test/app/versioned"].Versions
	if len(v) == 3 && (fmt.Sprint(v[0]) == fmt.Sprint(v[1]) || fmt.Sprint(v[1]) == fmt.Sprint(v[2]) ||
		fmt.Sprint(v[0]) == fmt.Sprint(v[2])) {
		t.Error("the versions of app/versioned are not all different")
	}

	types := got["lazybao-test/app/types"].Versions[0]
	if s, ok := types["string"].(string); !ok || len(s) < 8 {
		t.Errorf("string has the type %T, want a string of 8 characters or more", types["string"])
	}
	if types["number"] != float64(314159.265358) {
		t.Errorf("number is not float64(314159.265358)")
	}
	if types["boolean"] != true {
		t.Errorf("boolean is not true")
	}
	if v, ok := types["null"]; !ok || v != nil {
		t.Errorf("null has the type %T (present %v), want nil", v, ok)
	}
	if a, ok := types["array"].([]any); !ok || len(a) != 2 {
		t.Errorf("array has the type %T or the wrong length, want 2 elements", types["array"])
	}
	if o, ok := types["object"].(map[string]any); !ok || len(o) != 1 {
		t.Errorf("object has the type %T or the wrong length, want 1 key", types["object"])
	}
	ml, _ := types["multiline"].(string)
	lines := strings.Split(ml, "\n")
	if len(lines) != 3 {
		t.Fatalf("multiline has %d lines, want 3", len(lines))
	}
	for i, l := range lines {
		if len(l) < 8 {
			t.Errorf("multiline line %d is shorter than 8 characters", i+1)
		}
	}
}

// leaves returns each string of 8 characters or more and each number in v, also inside arrays and
// objects. It fails the test for a type that Needles does not walk, such as int or []string: a
// value of that type would never be a search term of the leak scan.
func leaves(t *testing.T, v any) []string {
	t.Helper()
	switch x := v.(type) {
	case nil, bool:
	case string:
		if len(x) >= 8 {
			return []string{x}
		}
	case float64:
		return []string{fmt.Sprint(x)}
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, leaves(t, e)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, e := range x {
			out = append(out, leaves(t, e)...)
		}
		return out
	default:
		t.Errorf("a seed value has the type %T; use string, float64, bool, nil, []any or map[string]any", v)
	}
	return nil
}

func TestNeedlesCoverSeedStrings(t *testing.T) {
	values := map[string]bool{}
	for _, n := range Needles() {
		values[n.Value] = true
	}
	for _, s := range Secrets() {
		for i, version := range s.Versions {
			for key, v := range version {
				for _, leaf := range leaves(t, v) {
					if !values[leaf] {
						t.Errorf("%s version %d key %s: a value is not a needle", s.Path, i+1, key)
					}
				}
			}
		}
	}
	if !values[RootToken] {
		t.Error("the root token is not a needle")
	}
	if !values[NarrowToken] {
		t.Error("the narrow token is not a needle")
	}
	if !values["314159.265358"] {
		t.Error("the number is not a needle")
	}
}

func TestNeedlesAreSafeSearchTerms(t *testing.T) {
	names := map[string]bool{}
	for _, n := range Needles() {
		if len(n.Value) < 8 {
			t.Errorf("needle %q is shorter than 8 characters", n.Name)
		}
		if names[n.Name] {
			t.Errorf("needle name %q is not unique", n.Name)
		}
		names[n.Name] = true
		if strings.Contains(n.Name, n.Value) {
			t.Errorf("needle name %q contains its value", n.Name)
		}
	}
}

// TestNeedlesHaveEditValues checks that each edit value is a search term of the leak scan.
func TestNeedlesHaveEditValues(t *testing.T) {
	values := EditValues()
	if len(values) < 4 {
		t.Fatalf("EditValues() has %d entries, want 4 or more", len(values))
	}
	for i, v := range values {
		found := false
		for _, n := range Needles() {
			if n.Value == v {
				found = true
			}
		}
		if !found {
			t.Errorf("edit value %d is not in Needles()", i+1)
		}
	}
}
