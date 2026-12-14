package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/sizecheck"
)

// defaultBaseline is where the size baseline lives, relative to the root.
const defaultBaseline = "scripts/size-baseline.txt"

// errChecksFailed is returned when a check found problems it has printed.
var errChecksFailed = errors.New("cadenza-check: failed; see above")

// runSize checks file and function sizes against the limits and the baseline.
func runSize(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("size", flag.ContinueOnError)
	baselinePath := fl.String("baseline", defaultBaseline, "baseline file")
	update := fl.Bool("update", false, "lower the baseline to today's sizes (never adds or raises an entry)")
	seed := fl.Bool("seed", false, "create the baseline from everything over a limit (only when none exists)")
	verbose := fl.Bool("v", false, "also list what is over a soft limit")
	if err := fl.Parse(args); err != nil {
		return err
	}
	files, err := listFiles()
	if err != nil {
		return err
	}
	b, err := loadBaseline(*baselinePath, *seed)
	if err != nil {
		return err
	}
	measures, err := sizecheck.Collect(os.DirFS("."), files, b, sizecheck.DefaultLimits())
	if err != nil {
		return err
	}
	switch {
	case *seed:
		return saveBaseline(*baselinePath, sizecheck.Seed(measures, b.Generated))
	case *update:
		return saveBaseline(*baselinePath, b.Shrink(measures))
	}
	return printReport(out, sizecheck.Check(measures, b), *verbose)
}

// listFiles returns the files git knows of, tracked or new, without ignored
// ones such as node_modules.
func listFiles() ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list files with git (run from the repository root): %w: %s", err, stderr.String())
	}
	var files []string
	for _, f := range strings.Split(string(raw), "\x00") {
		if _, err := os.Stat(f); f != "" && err == nil {
			files = append(files, f)
		}
	}
	return files, nil
}

func loadBaseline(path string, seeding bool) (sizecheck.Baseline, error) {
	f, err := os.Open(path) //nolint:gosec // the path is a flag given by the developer
	if errors.Is(err, os.ErrNotExist) && seeding {
		return sizecheck.NewBaseline(), nil
	}
	if err != nil {
		return sizecheck.Baseline{}, err
	}
	defer f.Close()
	if seeding {
		return sizecheck.Baseline{}, fmt.Errorf("%s exists; the baseline may only shrink: use -update", path)
	}
	return sizecheck.ParseBaseline(f)
}

func saveBaseline(path string, b sizecheck.Baseline) error {
	var buf bytes.Buffer
	if err := b.Write(&buf); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644) //nolint:gosec // a committed, public file
}

func printReport(out io.Writer, r sizecheck.Report, verbose bool) error {
	for _, f := range r.Failures {
		fmt.Fprintln(out, "FAIL", f)
	}
	for _, s := range r.Stale {
		fmt.Fprintln(out, "STALE", s)
	}
	if verbose {
		for _, w := range r.Warnings {
			fmt.Fprintf(out, "warn %s %s: %d (soft limit %d)\n", w.Path, w.Name, w.Value, w.Limit.Soft)
		}
	}
	fmt.Fprintf(out, "size: %d over a limit, %d stale baseline entries, %d over a soft limit (-v lists them)\n",
		len(r.Failures), len(r.Stale), len(r.Warnings))
	if !r.OK() {
		return errChecksFailed
	}
	return nil
}
