package cli

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// helpCommand handles a help request before any command runs: general help,
// `help <command>` and `--help`/`-h` on any command. done is false when args
// is not a help request.
func (a *App) helpCommand(args []string) (code int, done bool) {
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if args[0] == "help" && len(args) > 1 && args[1] != "-h" && args[1] != "--help" {
			cmd, ok := commands()[args[1]]
			if !ok {
				a.unknownCommand(args[1])
				return spec.ExitError, true
			}
			a.commandHelp(cmd)
			return 0, true
		}
		a.usage()
		return 0, true
	}
	cmd, ok := commands()[args[0]]
	if !ok {
		a.unknownCommand(args[0])
		return spec.ExitError, true
	}
	if helpRequested(args[1:]) {
		a.commandHelp(cmd)
		return 0, true
	}
	return 0, false
}

func (a *App) unknownCommand(name string) {
	fmt.Fprintf(a.Stderr, "cadenza: unknown command %q\n\n", name)
	a.usage()
}

// helpRequested reports whether args asks for help with -h or --help before
// a "--" separator.
func helpRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

// commandHelp prints one command's usage, flags, examples and exit codes.
func (a *App) commandHelp(c command) {
	if summary := strings.TrimSpace(c.Summary()); summary != "" {
		fmt.Fprintf(a.Stdout, "cadenza %s: %s\n\n", c.Name, summary)
	} else {
		fmt.Fprintf(a.Stdout, "cadenza %s\n\n", c.Name)
	}
	fmt.Fprintf(a.Stdout, "Usage:\n  cadenza %s\n", c.Usage)
	if c.Example != "" {
		fmt.Fprintf(a.Stdout, "\nExample:\n  cadenza %s\n", c.Example)
	}
	fmt.Fprintln(a.Stdout, "\nFlags:")
	flags := c.CurrentFlags()
	if len(flags) == 0 {
		fmt.Fprintln(a.Stdout, "  (none)")
	}
	for _, f := range flags {
		a.printFlag(f)
	}
	fmt.Fprintln(a.Stdout, "\nGlobal flags:")
	for _, f := range spec.GlobalFlags {
		a.printFlag(f)
	}
	fmt.Fprintln(a.Stdout, "\nExit codes:")
	for _, e := range commandExits(c.Command) {
		fmt.Fprintf(a.Stdout, "  %d  %s\n", e.Code, e.Meaning)
	}
}

func (a *App) printFlag(f spec.Flag) {
	if f.Value {
		fmt.Fprintf(a.Stdout, "  --%s VALUE\n", f.Name)
		return
	}
	fmt.Fprintf(a.Stdout, "  --%s\n", f.Name)
}

// commandExits is the command's own exit codes plus the common ones, with
// the command's meaning winning for a code it lists as well.
func commandExits(c spec.Command) []spec.ExitCode {
	seen := map[int]bool{}
	var out []spec.ExitCode
	for _, e := range c.Exits {
		if !seen[e.Code] {
			seen[e.Code] = true
			out = append(out, e)
		}
	}
	for _, e := range spec.CommonExits {
		if !seen[e.Code] {
			seen[e.Code] = true
			out = append(out, e)
		}
	}
	return out
}
