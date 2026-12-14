package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/baselines"
)

// runBaselines fails when a baseline gained or raised an entry since the
// merge base with the given branch.
func runBaselines(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("baselines", flag.ContinueOnError)
	against := fl.String("against", "origin/main", "branch whose merge base is the reference")
	if err := fl.Parse(args); err != nil {
		return err
	}
	base, err := git("merge-base", "HEAD", *against)
	if err != nil {
		return fmt.Errorf("find the merge base with %s (in CI, check out with fetch-depth: 0): %w", *against, err)
	}
	failed := false
	for _, k := range baselines.Kinds {
		grown, err := grownSince(strings.TrimSpace(base), k)
		if err != nil {
			return err
		}
		for _, g := range grown {
			failed = true
			fmt.Fprintf(out, "FAIL %s: %s\n", k.Path, g)
		}
	}
	if failed {
		fmt.Fprintln(out, "Baselines may only shrink: fix the new code instead of listing it (CONTRIBUTING.md).")
		return errChecksFailed
	}
	fmt.Fprintf(out, "baselines: none grew since %.12s\n", base)
	return nil
}

// grownSince compares one baseline file with its version at base. A file
// that didn't exist there is being introduced and has nothing to compare.
func grownSince(base string, k baselines.Kind) ([]string, error) {
	listed, err := git("ls-tree", "--name-only", base, "--", k.Path)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(listed) == "" {
		return nil, nil
	}
	old, err := git("show", base+":"+k.Path)
	if err != nil {
		return nil, err
	}
	now, err := os.ReadFile(k.Path)
	if err != nil {
		return nil, err
	}
	before, err := k.Parse(old)
	if err != nil {
		return nil, fmt.Errorf("%s at %.12s: %w", k.Path, base, err)
	}
	after, err := k.Parse(string(now))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", k.Path, err)
	}
	return baselines.Grown(before, after), nil
}

// git runs git and returns its standard output.
func git(args ...string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
