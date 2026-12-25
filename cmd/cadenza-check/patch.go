package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

// runPatch fails when a release branch, or a pull request to one, holds what a
// patch release may not (RELEASING.md). Until the branch's first release is
// out nothing is refused: its store build is still to be made.
func runPatch(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("patch", flag.ContinueOnError)
	against := fl.String("against", "origin/main", "the release branch a pull request goes into, or main for the whole branch")
	if err := fl.Parse(args); err != nil {
		return err
	}
	base, err := git("merge-base", "HEAD", *against)
	if err != nil {
		return fmt.Errorf("find the merge base with %s (in CI, check out with fetch-depth: 0): %w", *against, err)
	}
	base = strings.TrimSpace(base)
	before, err := comparedAt(base)
	if err != nil {
		return err
	}
	after, err := comparedAt("HEAD")
	if err != nil {
		return err
	}
	first, err := patchrules.FirstRelease(before[patchrules.AppJSON], after[patchrules.AppJSON])
	if err != nil {
		return err
	}
	tag, err := git("tag", "--list", first)
	if err != nil {
		return err
	}
	if strings.TrimSpace(tag) == "" {
		fmt.Fprintf(out, "patch: %s is not out yet, so everything may still change\n", first)
		return nil
	}
	// What the branch got before its first release was allowed.
	if _, err := git("merge-base", "--is-ancestor", base, first); err == nil {
		base = first
		if before, err = comparedAt(base); err != nil {
			return err
		}
	}
	diff, err := git("-c", "core.quotePath=false", "diff", "--name-only", "-z", "--no-renames", base, "HEAD")
	if err != nil {
		return err
	}
	broken, err := patchrules.Broken(splitNUL(diff), before, after)
	if err != nil {
		return err
	}
	if len(broken) == 0 {
		fmt.Fprintf(out, "patch: nothing since %.12s that phones with the %s build could not take\n", base, first)
		return nil
	}
	for _, b := range broken {
		fmt.Fprintln(out, "FAIL "+b)
	}
	fmt.Fprintln(out, "A patch release changes the native side only as a build of its own: set expo.runtimeVersion to its version (RELEASING.md).")
	return errChecksFailed
}

func comparedAt(commit string) (patchrules.Version, error) {
	v := patchrules.Version{}
	for _, f := range patchrules.Compared {
		text, err := git("show", commit+":"+f)
		if err != nil {
			return nil, err
		}
		v[f] = text
	}
	return v, nil
}
