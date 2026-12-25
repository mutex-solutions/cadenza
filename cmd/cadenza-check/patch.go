package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

// runPatch fails when the change since the merge base with a release branch
// holds what a patch release may not (RELEASING.md). Until the branch's first
// release is out nothing is refused: its store build is still to be made.
func runPatch(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("patch", flag.ContinueOnError)
	against := fl.String("against", "", "release branch the change goes into, such as origin/release/v0.3")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *against == "" {
		return fmt.Errorf("patch: give -against <release branch>")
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
	runtime, released, err := storeBuild(before[patchrules.AppJSON])
	if err != nil {
		return err
	}
	if !released {
		fmt.Fprintf(out, "patch: v%s is not out yet, so everything may still change\n", runtime)
		return nil
	}
	after, err := comparedAt("HEAD")
	if err != nil {
		return err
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
		fmt.Fprintf(out, "patch: nothing that phones with v%s or a database could not take\n", runtime)
		return nil
	}
	for _, b := range broken {
		fmt.Fprintln(out, "FAIL "+b)
	}
	fmt.Fprintln(out, "A patch release holds none of these: leave it on main for the next minor (RELEASING.md).")
	return errChecksFailed
}

// storeBuild is the version whose store build the phones of this branch have,
// and whether that release is out.
func storeBuild(appJSON string) (version string, released bool, err error) {
	var app struct {
		Expo struct {
			RuntimeVersion string `json:"runtimeVersion"`
		} `json:"expo"`
	}
	if err := json.Unmarshal([]byte(appJSON), &app); err != nil {
		return "", false, fmt.Errorf("%s: %w", patchrules.AppJSON, err)
	}
	version = app.Expo.RuntimeVersion
	tag, err := git("tag", "--list", "v"+version)
	return version, strings.TrimSpace(tag) != "", err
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
