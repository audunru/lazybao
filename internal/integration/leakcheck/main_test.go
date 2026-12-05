package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/audunru/lazybao/internal/integration/seed"
)

const marker = "test-marker-captured"

// The value has a quote and a backslash, so that its raw, %q and JSON forms differ.
var (
	plain     = seed.Needle{Name: "test needle", Value: `lazybao-it-x"y\z-0001`}
	multiline = seed.Needle{Name: "multi-line needle", Value: "first-line-aaaa\nsecond-line-bbbb\nok"}
	needles   = []seed.Needle{plain, multiline}
)

func jsonInner(t *testing.T, v string) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertOneFinding(t *testing.T, log, name string, line int) {
	t.Helper()
	found, _ := scan(log, needles, marker)
	if len(found) != 1 || found[0].needle != name || found[0].line != line {
		t.Fatalf("scan found %+v, want one finding of %q at line %d", found, name, line)
	}
}

func TestScanFindsRaw(t *testing.T) {
	assertOneFinding(t, marker+"\nerror: "+plain.Value+"\n", plain.Name, 2)
}

func TestScanFindsQuoted(t *testing.T) {
	assertOneFinding(t, marker+"\n\nerror: "+fmt.Sprintf("%q", plain.Value)+"\n", plain.Name, 3)
}

func TestScanFindsJSON(t *testing.T) {
	assertOneFinding(t, `{"data":`+jsonInner(t, plain.Value)+"}\n"+marker+"\n", plain.Name, 1)
}

func TestScanFindsIndentedMultilineLines(t *testing.T) {
	// The form of t.Log("x\n" + value) in the output of go test -v.
	log := marker + "\n    x_test.go:3: x\n        first-line-aaaa\n        second-line-bbbb\n        ok\n"
	found, _ := scan(log, needles, marker)
	if len(found) != 2 {
		t.Fatalf("scan found %+v, want 2 findings", found)
	}
	for i, line := range []int{3, 4} {
		if found[i].needle != multiline.Name || found[i].line != line {
			t.Errorf("finding %d = %+v, want %q at line %d", i, found[i], multiline.Name, line)
		}
	}
}

func TestScanFindsMultilineInOneLineForms(t *testing.T) {
	assertOneFinding(t, marker+"\nerror: "+fmt.Sprintf("%q", multiline.Value)+"\n", multiline.Name, 2)
}

func TestScanIgnoresShortLines(t *testing.T) {
	found, _ := scan(marker+"\nok\n", needles, marker)
	if len(found) != 0 {
		t.Fatalf("scan found %+v, want nothing", found)
	}
}

func TestScanCleanLog(t *testing.T) {
	found, captured := scan("=== RUN   TestA\n    "+marker+"\n--- PASS: TestA\n", needles, marker)
	if len(found) != 0 || !captured {
		t.Fatalf("scan = %+v, %v; want nothing, true", found, captured)
	}
}

func TestScanMissingMarker(t *testing.T) {
	if _, captured := scan("=== RUN   TestA\n--- PASS: TestA\n", needles, marker); captured {
		t.Fatal("captured = true for a log without the marker")
	}
}

func writeLog(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "test.log")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunReportsNameNotValue(t *testing.T) {
	leaky := seed.Needles()[0]
	var out bytes.Buffer
	code := run([]string{writeLog(t, seed.Marker+"\nerror: "+leaky.Value+"\n")}, &out)
	if code != 1 {
		t.Errorf("run = %d, want 1", code)
	}
	if !strings.Contains(out.String(), leaky.Name) || !strings.Contains(out.String(), "line 2") {
		t.Errorf("output %q does not name the needle and the line", out.String())
	}
	for _, f := range forms(leaky.Value) {
		if strings.Contains(out.String(), f) {
			t.Error("the output contains the value")
		}
	}
}

func TestRunMissingMarker(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{writeLog(t, "--- PASS: TestA\n")}, &out); code != 1 {
		t.Errorf("run = %d, want 1", code)
	}
	if !strings.Contains(out.String(), "the integration output was not captured") {
		t.Errorf("output %q does not say that the output was not captured", out.String())
	}
}

func TestRunCleanLog(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{writeLog(t, seed.Marker+"\n--- PASS: TestA\n")}, &out); code != 0 {
		t.Errorf("run = %d, want 0; output %q", code, out.String())
	}
}

func TestRunNoArgs(t *testing.T) {
	var out bytes.Buffer
	if code := run(nil, &out); code != 2 {
		t.Errorf("run = %d, want 2", code)
	}
	if !strings.Contains(out.String(), "usage") {
		t.Errorf("output %q has no usage line", out.String())
	}
}
