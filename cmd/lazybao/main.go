// Command lazybao is a terminal UI for OpenBao KV v2 secrets.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/audunru/lazybao/internal/buildinfo"
	"github.com/audunru/lazybao/internal/ui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lazybao", flag.ContinueOnError)
	// Parse writes its messages to a buffer: --help goes to stdout, an error to stderr.
	var parseOut bytes.Buffer
	fs.SetOutput(&parseOut)
	version := fs.Bool("version", false, "print the version and exit")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fs.SetOutput(stdout)
		fs.Usage()
		return 0
	}
	fs.SetOutput(stderr)
	if err != nil {
		_, _ = stderr.Write(parseOut.Bytes())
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
	if err := disableCoreDumps(); err != nil {
		_, _ = fmt.Fprintf(stderr, "lazybao: cannot disable core dumps: %v\n", err)
	}
	if !fileIsTerminal(stdin) || !fileIsTerminal(stdout) {
		_, _ = fmt.Fprintln(stderr, "lazybao: needs an interactive terminal")
		return 1
	}
	// Bubble Tea's own panic catching prints the panic value, which can hold a secret. ui.Safe
	// recovers every panic in the model and its commands instead.
	final, err := tea.NewProgram(ui.Safe(ui.New()),
		tea.WithInput(stdin), tea.WithOutput(stdout), tea.WithoutCatchPanics()).Run()
	return exitCode(final, err, stderr)
}

// exitCode reports how the program ended. It never prints err or a panic value: they can hold a
// secret.
func exitCode(final tea.Model, err error, stderr io.Writer) int {
	if ui.Crashed(final) {
		_, _ = fmt.Fprintln(stderr, "lazybao: internal error; please report it with the stack trace below")
		_, _ = stderr.Write(ui.CrashStack(final))
		return 70
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "lazybao: the terminal UI failed")
		return 1
	}
	return 0
}

// isTerminal reports whether a file descriptor is a terminal. Tests replace it.
var isTerminal = term.IsTerminal

// fileIsTerminal reports whether v is a file that is a terminal. A writer that is not a file is not one.
func fileIsTerminal(v any) bool {
	f, ok := v.(*os.File)
	return ok && f != nil && isTerminal(f.Fd())
}
