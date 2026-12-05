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

func TestNotATerminal(t *testing.T) {
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	var out, errOut bytes.Buffer
	if code := run(nil, in, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if want := "lazybao: needs an interactive terminal\n"; errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}
