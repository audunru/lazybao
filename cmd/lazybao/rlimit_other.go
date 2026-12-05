//go:build !unix

package main

// disableCoreDumps does nothing on systems without core dump limits.
func disableCoreDumps() error {
	return nil
}
