// Command leakcheck searches the log of an integration test run for the seed values and the tokens.
// It also fails when the log does not have the capture marker, because then it did not read the
// real output. It prints the name of a needle, never its value.
//
// Usage: go run ./internal/integration/leakcheck <logfile>
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/audunru/lazybao/internal/integration/seed"
)

type finding struct {
	needle string // Needle.Name
	line   int    // 1-based
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, stdout io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stdout, "usage: leakcheck <logfile>")
		return 2
	}
	log, err := os.ReadFile(args[0]) //nolint:gosec // G703: the operator names the log file.
	if err != nil {
		_, _ = fmt.Fprintln(stdout, "leakcheck: cannot read the log file")
		return 2
	}
	found, captured := scan(string(log), seed.Needles(), seed.Marker)
	for _, f := range found {
		_, _ = fmt.Fprintf(stdout, "leak: %s at line %d\n", f.needle, f.line)
	}
	if !captured {
		_, _ = fmt.Fprintln(stdout, "leakcheck: the integration output was not captured (no marker in the log)")
	}
	if len(found) > 0 || !captured {
		return 1
	}
	return 0
}

// scan returns one finding per needle and log line that has a form of the needle, and whether the
// log has the marker.
func scan(log string, needles []seed.Needle, marker string) (found []finding, captured bool) {
	for i, line := range strings.Split(log, "\n") {
		if strings.Contains(line, marker) {
			captured = true
		}
		for _, n := range needles {
			for _, f := range forms(n.Value) {
				if strings.Contains(line, f) {
					found = append(found, finding{needle: n.Name, line: i + 1})
					break
				}
			}
		}
	}
	return found, captured
}

// forms returns the forms of a value to search for: raw, %q without the outer quotes, JSON
// without the outer quotes, and each line of 8 characters or more of a multi-line value. go test
// -v indents the next lines of a multi-line log message, so a multi-line value is never on one
// line in raw form.
func forms(value string) []string {
	out := []string{value}
	q := strconv.Quote(value)
	out = append(out, q[1:len(q)-1])
	if j, err := json.Marshal(value); err == nil {
		out = append(out, string(j[1:len(j)-1]))
	}
	if strings.Contains(value, "\n") {
		for _, l := range strings.Split(value, "\n") {
			if len(l) >= 8 {
				out = append(out, l)
			}
		}
	}
	return out
}
