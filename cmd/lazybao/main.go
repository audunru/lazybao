// Command lazybao is a terminal UI for OpenBao KV v2 secrets.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/buildinfo"
	"github.com/audunru/lazybao/internal/hints"
	"github.com/audunru/lazybao/internal/ui"
)

// badSettings is the text when the client cannot start from the environment.
const badSettings = "lazybao: the connection settings are not valid; check the BAO_* and VAULT_* variables, " +
	"for example BAO_ADDR, BAO_CACERT, BAO_CAPATH, BAO_CLIENT_CERT, BAO_CLIENT_KEY and BAO_SKIP_VERIFY"

// usageEnv is the part of --help after the flags. It follows the "Connect" table in the README.
const usageEnv = `
Environment:
  BAO_ADDR         the address of OpenBao (default https://127.0.0.1:8200)
  BAO_TOKEN        the token; when it is not set, lazybao asks for it
  BAO_CACERT       a CA certificate file for TLS
  BAO_SKIP_VERIFY  do not verify the TLS certificate
  BAO_NAMESPACE    the namespace
When a BAO_* variable is not set, the client also reads the same name with VAULT_.

To use the token of 'bao login': BAO_TOKEN=$(cat ~/.vault-token) lazybao

Keys: press ? in the app, or see the README.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lazybao", flag.ContinueOnError)
	// Parse writes its messages to a buffer: --help goes to stdout, an error to stderr.
	var parseOut bytes.Buffer
	fs.SetOutput(&parseOut)
	version := fs.Bool("version", false, "print the version and exit")
	var mounts []string
	fs.Func("mount", "a KV v2 mount to show (repeatable); lazybao then does not list the mounts", parseMount(&mounts))
	hideAfter := fs.Duration("hide-after", 30*time.Second, "hide shown values after this idle time")
	readOnly := fs.Bool("read-only", false, "disable all writes")
	hintsFile := fs.String("hints", "", "a JSON `file` with a text for each <mount>/<path>, shown on quit under each written path (default $LAZYBAO_HINTS)")
	fs.Usage = func() {
		_, _ = io.WriteString(fs.Output(), "lazybao is a terminal UI for OpenBao KV v2 secrets.\n\nUsage: lazybao [flags]\n\nFlags:\n")
		fs.PrintDefaults()
		_, _ = io.WriteString(fs.Output(), usageEnv)
	}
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
	if *hideAfter <= 0 {
		_, _ = fmt.Fprintln(stderr, "lazybao: --hide-after must be more than 0")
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
	if *hintsFile == "" {
		*hintsFile = os.Getenv("LAZYBAO_HINTS")
	}
	var hintTexts map[string]string
	if *hintsFile != "" {
		if hintTexts, err = hints.Load(*hintsFile); err != nil {
			// The error has the file name and the position only, no text from the file.
			_, _ = fmt.Fprintf(stderr, "lazybao: %v\n", err)
			return 2
		}
	}
	if err := disableCoreDumps(); err != nil {
		_, _ = fmt.Fprintf(stderr, "lazybao: cannot disable core dumps: %v\n", err)
	}
	if !fileIsTerminal(stdin) || !fileIsTerminal(stdout) {
		_, _ = fmt.Fprintln(stderr, "lazybao: needs an interactive terminal")
		return 1
	}
	client, err := bao.FromEnv()
	if err != nil {
		// A fixed text: an error from the client can hold a setting that we did not check.
		// The variable names are not secret, so the text names the ones to check.
		_, _ = fmt.Fprintln(stderr, badSettings)
		return 1
	}
	final, err := newProgram(ui.Safe(ui.New(client, ui.Options{Mounts: mounts, HideAfter: *hideAfter, ReadOnly: *readOnly})), stdin, stdout).Run()
	code := exitCode(final, err, stderr)
	// The alternate screen is closed now, so the summary stays in the terminal.
	_, _ = io.WriteString(stdout, ui.Summary(final, hintTexts))
	return code
}

// parseMount returns the function for the --mount flag. It adds the mount name without the
// slashes at the start and at the end, and skips a name that it already has.
func parseMount(mounts *[]string) func(string) error {
	return func(v string) error {
		name := strings.Trim(v, "/")
		if name == "" {
			return errors.New("--mount: the mount name is empty")
		}
		if !slices.Contains(*mounts, name) {
			*mounts = append(*mounts, name)
		}
		return nil
	}
}

// newProgram returns the Bubble Tea program for m. It calls scrubDebugEnv first, because
// tea.NewProgram reads TEA_TRACE.
func newProgram(m tea.Model, stdin *os.File, stdout io.Writer) *tea.Program {
	scrubDebugEnv()
	// Bubble Tea's own panic catching prints the panic value, which can hold a secret. ui.Safe
	// recovers every panic in the model and its commands instead.
	return tea.NewProgram(m, tea.WithInput(stdin), tea.WithOutput(stdout), tea.WithoutCatchPanics())
}

// scrubDebugEnv unsets the debug variables of Bubble Tea. With TEA_TRACE set, Run writes every
// input and every rendered frame to that file, and with TEA_DEBUG set, a caught panic is written
// with its value to a file in the working directory. Both can hold a secret or a token.
func scrubDebugEnv() {
	_ = os.Unsetenv("TEA_TRACE")
	_ = os.Unsetenv("TEA_DEBUG")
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
