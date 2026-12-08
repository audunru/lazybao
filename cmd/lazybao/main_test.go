package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/buildinfo"
	"github.com/audunru/lazybao/internal/ui"
)

func TestVersionFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, os.Stdin, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if want := buildinfo.String() + "\n"; out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
}

func TestUnknownFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--nope"}, os.Stdin, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "Usage") {
		t.Errorf("stderr = %q, want it to contain Usage", errOut.String())
	}
}

func TestExtraArgument(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"extra"}, os.Stdin, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

func TestHelpFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, os.Stdin, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	for _, want := range []string{"Usage: lazybao [flags]", "-read-only", "BAO_ADDR", "BAO_TOKEN", "~/.vault-token"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout = %q, want it to contain %q", out.String(), want)
		}
	}
	if strings.Contains(out.String(), "$(cat ~/.vault-token)") {
		t.Errorf("stdout = %q, want no workaround for ~/.vault-token", out.String())
	}
	if errOut.Len() != 0 {
		t.Errorf("stderr = %q, want it empty", errOut.String())
	}
}

// openDevNull returns a file that the faked isTerminal can tell apart by its descriptor.
func openDevNull(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func fakeTerminals(t *testing.T, terminals ...*os.File) {
	t.Helper()
	old := isTerminal
	t.Cleanup(func() { isTerminal = old })
	isTerminal = func(fd uintptr) bool {
		for _, f := range terminals {
			if f.Fd() == fd {
				return true
			}
		}
		return false
	}
}

const notATerminal = "lazybao: needs an interactive terminal\n"

func TestNotATerminal(t *testing.T) {
	in, out := openDevNull(t), openDevNull(t)
	fakeTerminals(t, out)
	var errOut bytes.Buffer
	if code := run(nil, in, out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if errOut.String() != notATerminal {
		t.Errorf("stderr = %q, want %q", errOut.String(), notATerminal)
	}
}

func TestStdoutNotATerminal(t *testing.T) {
	in, out := openDevNull(t), openDevNull(t)
	fakeTerminals(t, in)
	var errOut bytes.Buffer
	if code := run(nil, in, out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if errOut.String() != notATerminal {
		t.Errorf("stderr = %q, want %q", errOut.String(), notATerminal)
	}
}

func TestStdoutNotAFile(t *testing.T) {
	in := openDevNull(t)
	fakeTerminals(t, in)
	var out, errOut bytes.Buffer
	if code := run(nil, in, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if errOut.String() != notATerminal {
		t.Errorf("stderr = %q, want %q", errOut.String(), notATerminal)
	}
}

func TestBadSettings(t *testing.T) {
	const marker = "MARKER-4f2a"
	t.Setenv("BAO_CACERT", filepath.Join(t.TempDir(), marker, "ca.pem"))
	in, out := openDevNull(t), openDevNull(t)
	fakeTerminals(t, in, out)
	var errOut bytes.Buffer
	if code := run(nil, in, out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	const want = "lazybao: the connection settings are not valid; check the BAO_* and VAULT_* variables, " +
		"for example BAO_ADDR, BAO_CACERT, BAO_CAPATH, BAO_CLIENT_CERT, BAO_CLIENT_KEY and BAO_SKIP_VERIFY\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
	if strings.Contains(errOut.String(), marker) {
		t.Error("stderr contains the setting value")
	}
}

type panicOnKey struct{}

func (panicOnKey) Init() tea.Cmd                       { return nil }
func (panicOnKey) Update(tea.Msg) (tea.Model, tea.Cmd) { panic("SECRET-VALUE-123") }
func (panicOnKey) View() tea.View                      { return tea.NewView("") }

func TestExitCodeAfterCrash(t *testing.T) {
	final, _ := ui.Safe(panicOnKey{}).Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	var errOut bytes.Buffer
	if code := exitCode(final, nil, &errOut); code != 70 {
		t.Fatalf("exit code = %d, want 70", code)
	}
	const head = "lazybao: internal error; please report it with the stack trace below\n"
	if !strings.HasPrefix(errOut.String(), head) {
		t.Errorf("stderr = %q, want prefix %q", errOut.String(), head)
	}
	if !bytes.Contains(errOut.Bytes(), ui.CrashStack(final)) {
		t.Error("stderr does not contain the crash stack")
	}
	if strings.Contains(errOut.String(), "SECRET-VALUE-123") {
		t.Error("stderr contains the panic value")
	}
}

func TestExitCodeAfterRunError(t *testing.T) {
	var errOut bytes.Buffer
	if code := exitCode(ui.New(testClient(t), ui.Options{}), errors.New("SECRET-VALUE-123"), &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if errOut.String() != "lazybao: the terminal UI failed\n" {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func TestExitCodeAfterQuit(t *testing.T) {
	var errOut bytes.Buffer
	if code := exitCode(ui.Safe(ui.New(testClient(t), ui.Options{})), nil, &errOut); code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit code = %d, stderr = %q, want 0 and empty", code, errOut.String())
	}
}

func TestScrubDebugEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEA_TRACE", dir+"/trace.log")
	t.Setenv("TEA_DEBUG", "true")
	scrubDebugEnv()
	for _, k := range []string{"TEA_TRACE", "TEA_DEBUG"} {
		if v, ok := os.LookupEnv(k); ok {
			t.Errorf("%s = %q after scrubDebugEnv, want it unset", k, v)
		}
	}
}

func TestNewProgramScrubsDebugEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEA_TRACE", dir+"/trace.log")
	t.Setenv("TEA_DEBUG", "true")
	in, out := openDevNull(t), openDevNull(t)
	if newProgram(ui.New(testClient(t), ui.Options{}), in, out) == nil {
		t.Fatal("newProgram returned nil")
	}
	for _, k := range []string{"TEA_TRACE", "TEA_DEBUG"} {
		if v, ok := os.LookupEnv(k); ok {
			t.Errorf("%s = %q after newProgram, want it unset", k, v)
		}
	}
}

// testClient returns a client for the model. The tests do not run the program, so it sends no
// request.
func testClient(t *testing.T) bao.Client {
	t.Helper()
	c, err := bao.New(bao.Config{Address: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMountFlagNormalizes(t *testing.T) {
	var mounts []string
	f := parseMount(&mounts)
	for _, v := range []string{"secret/", "team/kv", "secret"} {
		if err := f(v); err != nil {
			t.Fatalf("parseMount(%q) = %v", v, err)
		}
	}
	if want := []string{"secret", "team/kv"}; !slices.Equal(mounts, want) {
		t.Errorf("mounts = %q, want %q", mounts, want)
	}
}

func TestMountFlagEmpty(t *testing.T) {
	for _, v := range []string{"", "/"} {
		var out, errOut bytes.Buffer
		if code := run([]string{"--mount", v}, os.Stdin, &out, &errOut); code != 2 {
			t.Fatalf("%q: exit code = %d, want 2", v, code)
		}
		if !strings.Contains(errOut.String(), "--mount") {
			t.Errorf("%q: stderr = %q, want it to contain --mount", v, errOut.String())
		}
	}
}

func TestHelpListsMount(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, os.Stdin, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "-mount") {
		t.Errorf("stdout = %q, want it to contain -mount", out.String())
	}
}

func TestHideAfterFlag(t *testing.T) {
	for _, v := range []string{"0s", "-1s"} {
		var out, errOut bytes.Buffer
		if code := run([]string{"--hide-after", v}, os.Stdin, &out, &errOut); code != 2 {
			t.Fatalf("%q: exit code = %d, want 2", v, code)
		}
		if !strings.Contains(errOut.String(), "--hide-after") {
			t.Errorf("%q: stderr = %q, want it to contain --hide-after", v, errOut.String())
		}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"--hide-after", "x"}, os.Stdin, &out, &errOut); code != 2 {
		t.Fatalf("x: exit code = %d, want 2", code)
	}
}

func TestHideAfterFlagValid(t *testing.T) {
	// The program may start the client from the environment: send nothing to a real server.
	t.Setenv("BAO_ADDR", "http://127.0.0.1:1")
	for _, name := range []string{"BAO_TOKEN", "VAULT_ADDR", "VAULT_TOKEN"} {
		t.Setenv(name, "")
	}
	// No token from the file of the developer.
	t.Setenv("HOME", t.TempDir())
	in, out := openDevNull(t), openDevNull(t)
	fakeTerminals(t, out)
	var errOut bytes.Buffer
	if code := run([]string{"--hide-after", "1m"}, in, out, &errOut); code == 2 {
		t.Fatalf("exit code = %d, want not 2", code)
	}
	if strings.Contains(errOut.String(), "--hide-after") {
		t.Errorf("stderr = %q, want no --hide-after", errOut.String())
	}
}

func TestHelpListsHideAfter(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, os.Stdin, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	for _, want := range []string{"-hide-after", "(default 30s)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout = %q, want it to contain %q", out.String(), want)
		}
	}
}

func TestReadOnlyFlag(t *testing.T) {
	// The program may start the client from the environment: send nothing to a real server.
	t.Setenv("BAO_ADDR", "http://127.0.0.1:1")
	for _, name := range []string{"BAO_TOKEN", "VAULT_ADDR", "VAULT_TOKEN"} {
		t.Setenv(name, "")
	}
	// No token from the file of the developer.
	t.Setenv("HOME", t.TempDir())
	in, out := openDevNull(t), openDevNull(t)
	fakeTerminals(t, out)
	var errOut bytes.Buffer
	if code := run([]string{"--read-only"}, in, out, &errOut); code == 2 {
		t.Fatalf("exit code = %d, want not 2", code)
	}
}

// hintFile writes content to a new hint file and returns its name.
func hintFile(t *testing.T, content string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "hints.json")
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

// runHints runs with args and no terminal: a hint file that loads gives exit code 1 at the
// terminal check.
func runHints(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, os.Stdin, &out, &errOut)
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want it empty", out.String())
	}
	return code, errOut.String()
}

func TestHintsFlagInvalid(t *testing.T) {
	t.Setenv("LAZYBAO_HINTS", "")
	name := hintFile(t, "{\n  \"secret/a\": \"HINT-CONTENT-1\",\n  \"secret/b\": x\n}")
	code, errOut := runHints(t, "--hints", name)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if want := "lazybao: the hint file \"" + name + "\" is not valid JSON: line 3, column 15\n"; errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
}

func TestHintsFlagMissing(t *testing.T) {
	t.Setenv("LAZYBAO_HINTS", "")
	name := filepath.Join(t.TempDir(), "nope.json")
	code, errOut := runHints(t, "--hints", name)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if want := "lazybao: cannot read the hint file \"" + name + "\": it does not exist\n"; errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
}

func TestHintsEnv(t *testing.T) {
	name := hintFile(t, "[]")
	t.Setenv("LAZYBAO_HINTS", name)
	code, errOut := runHints(t)
	if code != 2 || !strings.Contains(errOut, name) {
		t.Errorf("exit code = %d, stderr = %q; want 2 and the file name", code, errOut)
	}
}

func TestHintsFlagBeforeEnv(t *testing.T) {
	t.Setenv("LAZYBAO_HINTS", hintFile(t, "[]"))
	code, errOut := runHints(t, "--hints", hintFile(t, `{"secret/a": "restart"}`))
	if code != 1 || errOut != notATerminal {
		t.Errorf("exit code = %d, stderr = %q; want 1 and %q", code, errOut, notATerminal)
	}
}

func TestHelpListsHints(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, os.Stdin, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	for _, want := range []string{"-hints file", "$LAZYBAO_HINTS"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout = %q, want it to contain %q", out.String(), want)
		}
	}
}
