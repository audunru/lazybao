//go:build unix

package main

import "syscall"

// disableCoreDumps sets the core file size limit to 0, so that a crash cannot write the memory of
// the process, with its secrets, to disk.
func disableCoreDumps() error {
	return syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 0, Max: 0})
}
