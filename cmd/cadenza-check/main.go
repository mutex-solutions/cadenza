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
       cadenza-check names
       cadenza-check licenses [-policy file]
       cadenza-check notices [-update]
       cadenza-check contents <release archive or exported image>...
       cadenza-check baselines [-against branch]
       cadenza-check patch
       cadenza-check changes (-base commit [-head commit] | -all)
       cadenza-check shard -total n -index i [-weights file] [-packages file]
       cadenza-check quarantine [-list file]
       cadenza-check ci-time [-runs file] [-budget 10m] [-summary file]
       cadenza-check nightly [-jobs file] [-attempt n] [-details file]
       cadenza-check key-marker -key file <file or folder>...
`

// commands maps each command name to the function that runs it with its
// arguments, standard output and standard error.
var commands = map[string]func(args []string, stdout, stderr io.Writer) error{
	"size":       func(a []string, o, _ io.Writer) error { return runSize(a, o) },
	"names":      func(a []string, o, _ io.Writer) error { return runNames(a, o) },
	"licenses":   func(a []string, o, _ io.Writer) error { return runLicenses(a, o) },
	"notices":    func(a []string, o, _ io.Writer) error { return runNotices(a, o) },
	"contents":   func(a []string, o, _ io.Writer) error { return runContents(a, o) },
	"baselines":  func(a []string, o, _ io.Writer) error { return runBaselines(a, o) },
	"patch":      func(a []string, o, _ io.Writer) error { return runPatch(a, o) },
	"changes":    runChanges,
	"shard":      func(a []string, o, _ io.Writer) error { return runShard(a, o) },
	"quarantine": func(a []string, o, _ io.Writer) error { return runQuarantine(a, o) },
	"ci-time":    func(a []string, o, _ io.Writer) error { return runCITime(a, o) },
	"nightly":    func(a []string, o, _ io.Writer) error { return runNightly(a, o) },
	"key-marker": func(a []string, o, _ io.Writer) error { return runKeyMarker(a, o) },
}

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
