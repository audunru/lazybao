package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/audunru/lazybao/internal/buildinfo"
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
	if !strings.Contains(errOut.String(), "Usage") {
		t.Errorf("stderr = %q, want it to contain Usage", errOut.String())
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
