//go:build integration

package ui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

// seedVersion1 returns version 1 of the seed secret at path.
func seedVersion1(t *testing.T, path string) map[string]any {
	t.Helper()
	for _, s := range seed.Secrets() {
		if s.Path == path {
			return s.Versions[0]
		}
	}
	t.Fatalf("no seed secret at %s", path)
	return nil
}

// openSeedSecret goes to path and opens it. The first enter confirms the go-to input and selects the
// secret; the second opens it.
func openSeedSecret(tm interface{ Send(tea.Msg) }, path string) {
	goTo(tm, "secret/"+path)
	tm.Send(enter)
	tm.Send(enter)
}

func TestViewTypes(t *testing.T) {
	path := seed.Prefix + "/app/types"
	data := seedVersion1(t, path)
	tm, f := startReal(t, seed.RootToken, ui.Options{})
	f.waitFor(t, "secret/")
	openSeedSecret(tm, path)
	f.waitFor(t, "version 1")
	f.waitFor(t, masked)
	// No value shows before the user shows it. Print the key name only on a hit.
	for _, n := range seed.Needles() {
		if strings.HasPrefix(n.Name, path+" ") && f.anyContains(n.Value) {
			t.Errorf("a frame shows %s before a", n.Name)
		}
	}
	tm.Send(keyA)
	array := data["array"].([]any)
	object := data["object"].(map[string]any)
	want := []string{
		data["string"].(string),
		fmt.Sprint(data["number"]),
		"true",
		"null",
		fmt.Sprintf("%q,", array[0]),
		fmt.Sprintf("%q: %q", "nested", object["nested"]),
	}
	want = append(want, strings.Split(data["multiline"].(string), "\n")...)
	for _, s := range want {
		f.waitFor(t, s)
	}
	finish(t, tm, keyQ)
}

func TestViewNarrow(t *testing.T) {
	tm, f := startReal(t, seed.NarrowToken, ui.Options{})
	f.waitFor(t, "secret/")
	openSeedSecret(tm, seed.Prefix+"/app/db")
	for _, s := range []string{"version 1", "password", "username", masked} {
		f.waitFor(t, s)
	}
	finish(t, tm, keyQ)
}
