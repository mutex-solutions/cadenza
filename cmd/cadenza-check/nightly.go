package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/nightly"
)

// runNightly prints `verdict=passed|retry|report`: what to do about a
// finished nightly run (scripts/nightly-report.sh does it). Why, as a Markdown list, goes to -details.
func runNightly(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("nightly", flag.ContinueOnError)
	jobs := fl.String("jobs", "-", "GitHub API list of the run's jobs (JSON; - reads standard input)")
	attempt := fl.Int("attempt", 1, "which attempt of this night the run is, from 1")
	details := fl.String("details", "", "file to write the jobs that did not pass to")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *attempt < 1 {
		return fmt.Errorf("nightly: -attempt must be at least 1")
	}
	body, err := readInput(*jobs)
	if err != nil {
		return err
	}
	parsed, err := nightly.Parse(strings.NewReader(body))
	if err != nil {
		return err
	}
	verdict, why := nightly.Judge(parsed, *attempt)
	if *details != "" {
		var list strings.Builder
		for _, line := range why {
			fmt.Fprintf(&list, "- %s\n", line)
		}
		if err := os.WriteFile(*details, []byte(list.String()), 0o600); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "verdict=%s\n", verdict)
	return err
}
