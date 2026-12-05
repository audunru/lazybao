// Package buildinfo holds the version data that the release build sets with -ldflags.
package buildinfo

import "fmt"

// These variables are set at build time with -ldflags -X.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns the one-line version text.
func String() string {
	return fmt.Sprintf("lazybao %s (%s, %s)", Version, Commit, Date)
}
