// Command cadenza-keyhelper will keep the keys that agents' programs may use,
// under an account of its own. It is not finished: every subcommand refuses
// and nothing listens. No release has it.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run refuses every subcommand: 1 for one it will have, 2 for any other.
func run(args []string, errs io.Writer) int {
	known := []string{keyhelper.CommandServe, keyhelper.CommandRecheck, keyhelper.CommandAllow, keyhelper.CommandReset, keyhelper.CommandRemove, keyhelper.CommandWords}
	takes := 1
	if len(args) > 0 && args[0] == keyhelper.CommandAllow {
		takes = 2 // the user
	}
	if len(args) != takes || !slices.Contains(known, args[0]) {
		fmt.Fprintln(errs, "usage: cadenza-keyhelper serve | recheck | allow <user> | reset | remove | words")
		return 2
	}
	fmt.Fprintf(errs, "cadenza-keyhelper %s: not finished yet, nothing was done\n", args[0])
	return 1
}
