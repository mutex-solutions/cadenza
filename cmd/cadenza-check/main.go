// Command cadenza-check runs the repository checks that aren't a linter:
//
//	cadenza-check size [-update] [-v]   file and function size limits, with a shrink-only baseline
//	cadenza-check licenses              licences of Go and npm dependencies
//	cadenza-check baselines             no baseline gained or raised an entry since origin/main
//
// `make check` runs both from the repository root.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// usage is printed for a missing or unknown command.
const usage = `usage: cadenza-check size [-update] [-seed] [-v] [-baseline file]
       cadenza-check licenses [-policy file]
       cadenza-check baselines [-against branch]
`

// run dispatches a command and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "size":
		err = runSize(args[1:], stdout)
	case "licenses":
		err = runLicenses(args[1:], stdout)
	case "baselines":
		err = runBaselines(args[1:], stdout)
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
