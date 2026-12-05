// Command lazybao is a terminal UI for OpenBao KV v2 secrets.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/buildinfo"
	"github.com/audunru/lazybao/internal/ui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lazybao", flag.ContinueOnError)
	fs.SetOutput(stderr)
	version := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "lazybao: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return 2
	}
	if *version {
		_, _ = fmt.Fprintln(stdout, buildinfo.String())
		return 0
	}
	if !isTerminal(stdin) || !isTerminal(stdout) {
		_, _ = fmt.Fprintln(stderr, "lazybao: needs an interactive terminal")
		return 1
	}
	if _, err := tea.NewProgram(ui.New(), tea.WithInput(stdin), tea.WithOutput(stdout)).Run(); err != nil {
		_, _ = fmt.Fprintln(stderr, "lazybao: the terminal UI failed")
		return 1
	}
	return 0
}

// isTerminal reports whether v is a character device. A writer that is not a file is not one.
func isTerminal(v any) bool {
	f, ok := v.(*os.File)
	if !ok || f == nil {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
