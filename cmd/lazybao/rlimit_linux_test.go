//go:build linux

package main

import (
	"syscall"
	"testing"
)

func TestCoreDumpsDisabled(t *testing.T) {
	if err := disableCoreDumps(); err != nil {
		t.Fatal(err)
	}
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil {
		t.Fatal(err)
	}
	if lim.Cur != 0 {
		t.Errorf("RLIMIT_CORE Cur = %d, want 0", lim.Cur)
	}
}
