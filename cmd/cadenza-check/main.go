// Command cadenza-check runs the repository checks that aren't a linter:
//
//	cadenza-check size [-update] [-v]   file and function size limits, with a shrink-only baseline
//	cadenza-check licenses              licences of Go and npm dependencies
//	cadenza-check baselines             no baseline gained or raised an entry since origin/main
//	cadenza-check changes               which CI areas a change needs (go, web, android, macos)
//	cadenza-check shard                 the packages of one Go test shard
//	cadenza-check quarantine            the go test pattern of the quarantined flaky tests
//	cadenza-check ci-time               recent CI runs against the CI time budget
//
// `make check` runs size, licenses and baselines from the repository root;
// CI runs the others (.github/workflows/ci.yml).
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
       cadenza-check changes (-base commit [-head commit] | -all)
       cadenza-check shard -total n -index i [-weights file] [-packages file]
       cadenza-check quarantine [-list file]
       cadenza-check ci-time [-runs file] [-budget 10m] [-summary file]
`

// commands maps each command name to the function that runs it with its
// arguments, standard output and standard error.
var commands = map[string]func(args []string, stdout, stderr io.Writer) error{
	"size":       func(a []string, o, _ io.Writer) error { return runSize(a, o) },
	"licenses":   func(a []string, o, _ io.Writer) error { return runLicenses(a, o) },
	"baselines":  func(a []string, o, _ io.Writer) error { return runBaselines(a, o) },
	"changes":    runChanges,
	"shard":      func(a []string, o, _ io.Writer) error { return runShard(a, o) },
	"quarantine": func(a []string, o, _ io.Writer) error { return runQuarantine(a, o) },
	"ci-time":    func(a []string, o, _ io.Writer) error { return runCITime(a, o) },
}

// run dispatches a command and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || commands[args[0]] == nil {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err := commands[args[0]](args[1:], stdout, stderr); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
