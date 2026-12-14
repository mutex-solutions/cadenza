package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/devtools/changes"
	"github.com/mutex-solutions/cadenza/internal/devtools/citime"
	"github.com/mutex-solutions/cadenza/internal/devtools/quarantine"
	"github.com/mutex-solutions/cadenza/internal/devtools/shard"
)

// Files the CI commands read, relative to the repository root.
const (
	defaultWeights    = "scripts/test-weights.txt"
	defaultQuarantine = "scripts/flaky-tests.txt"
)

// slowestRunsShown is how many runs the CI time report lists.
const slowestRunsShown = 10

// runChanges prints `<area>=true|false` lines for $GITHUB_OUTPUT: the areas
// the change between two commits needs, or every area with -all. Why each
// area is set goes to log.
func runChanges(args []string, out, log io.Writer) error {
	fl := flag.NewFlagSet("changes", flag.ContinueOnError)
	base := fl.String("base", "", "commit the change is compared with")
	head := fl.String("head", "HEAD", "commit with the change")
	all := fl.Bool("all", false, "every area (pushes to main, nightly runs)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	set := changes.All()
	if !*all {
		if *base == "" {
			return fmt.Errorf("changes: give -base <commit> or -all")
		}
		// NUL-separated and unquoted, so names with spaces or non-ASCII
		// letters arrive as they are.
		diff, err := git("-c", "core.quotePath=false", "diff", "--name-only", "-z", "--no-renames", *base, *head)
		if err != nil {
			return err
		}
		var why map[changes.Area][]string
		set, why = changes.For(splitNUL(diff))
		for _, a := range changes.Areas {
			if len(why[a]) > 0 {
				fmt.Fprintf(log, "%s: %s\n", a, strings.Join(why[a], " "))
			}
		}
	}
	for _, a := range changes.Areas {
		fmt.Fprintf(out, "%s=%t\n", a, set[a])
	}
	return nil
}

// runShard prints the packages of one test shard, one per line, from a
// package list (one import path per line; "-" reads standard input).
func runShard(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("shard", flag.ContinueOnError)
	total := fl.Int("total", 1, "number of shards")
	index := fl.Int("index", 1, "this shard, from 1 to -total")
	weights := fl.String("weights", defaultWeights, "test time per package")
	packages := fl.String("packages", "-", "file listing the packages (go list ./...)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *index < 1 || *index > *total {
		return fmt.Errorf("shard: -index must be between 1 and %d", *total)
	}
	raw, err := os.ReadFile(*weights)
	if err != nil {
		return err
	}
	w, err := shard.ParseWeights(strings.NewReader(string(raw)))
	if err != nil {
		return fmt.Errorf("%s: %w", *weights, err)
	}
	list, err := readInput(*packages)
	if err != nil {
		return err
	}
	for _, p := range shard.Split(strings.Fields(list), w, *total)[*index-1] {
		fmt.Fprintln(out, p)
	}
	return nil
}

// runQuarantine prints the go test pattern of the quarantined tests (empty
// when there are none), after checking every entry has a date and an issue.
// With -issues it prints each entry's issue instead (the nightly check looks
// them up); with -expired it fails when an entry is older than the limit.
func runQuarantine(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("quarantine", flag.ContinueOnError)
	list := fl.String("list", defaultQuarantine, "the flaky-test list")
	issues := fl.Bool("issues", false, "print the issue of every entry")
	expired := fl.Bool("expired", false, "fail when an entry is older than the quarantine limit")
	if err := fl.Parse(args); err != nil {
		return err
	}
	raw, err := os.ReadFile(*list)
	if err != nil {
		return err
	}
	entries, err := quarantine.Parse(strings.NewReader(string(raw)))
	if err != nil {
		return fmt.Errorf("%s: %w", *list, err)
	}
	switch {
	case *issues:
		for _, e := range entries {
			fmt.Fprintln(out, e.Issue)
		}
	case *expired:
		old := quarantine.Expired(entries, time.Now(), quarantine.MaxAge)
		for _, o := range old {
			fmt.Fprintln(out, "FAIL", o)
		}
		if len(old) > 0 {
			return errChecksFailed
		}
	default:
		fmt.Fprintln(out, quarantine.Pattern(entries))
	}
	return nil
}

// runCITime reports recent CI runs against the CI time budget: a Markdown
// table appended to -summary and a GitHub warning when the median is over.
func runCITime(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("ci-time", flag.ContinueOnError)
	runs := fl.String("runs", "-", "GitHub API list of workflow runs (JSON; - reads standard input)")
	budget := fl.Duration("budget", citime.Budget, "wall-clock budget per run")
	summary := fl.String("summary", "", "file to append the Markdown report to (default: standard output)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	body, err := readInput(*runs)
	if err != nil {
		return err
	}
	parsed, err := citime.Parse(strings.NewReader(body))
	if err != nil {
		return err
	}
	rep := citime.Summarize(parsed, *budget)
	if err := writeReport(*summary, rep.Markdown(*budget, slowestRunsShown), out); err != nil {
		return err
	}
	if rep.OverBudget(*budget) {
		fmt.Fprintf(out, "::warning::CI takes %s (median of %d pull request runs), over the %s budget (ADR-0019, CONTRIBUTING.md)\n",
			rep.Median.Round(time.Second), len(rep.Runs), *budget)
	}
	return nil
}

// splitNUL splits NUL-terminated names, dropping the empty last one.
func splitNUL(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// readInput reads a file, or standard input for "-".
func readInput(path string) (string, error) {
	var raw []byte
	var err error
	if path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	return string(raw), err
}

// writeReport appends text to a file, or writes it to out when path is "".
func writeReport(path, text string, out io.Writer) error {
	if path == "" {
		_, err := io.WriteString(out, text)
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(f, text); err != nil {
		return fmt.Errorf("write %s: %w", path, errors.Join(err, f.Close()))
	}
	return f.Close()
}
