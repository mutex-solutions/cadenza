package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

// runPatch fails when phones with the store build that HEAD's runtime version
// names could not take HEAD over the air (RELEASING.md). It compares with that
// release's tag and not with a branch: releases are squashed onto their
// branch, so a common ancestor can be older than the last releases.
func runPatch(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("patch", flag.ContinueOnError)
	if err := fl.Parse(args); err != nil {
		return err
	}
	after, err := comparedAt("HEAD")
	if err != nil {
		return err
	}
	build, err := patchrules.ReadBuild(after[patchrules.AppJSON])
	if err != nil {
		return err
	}
	tag := "v" + build.Runtime
	found, err := git("tag", "--list", tag)
	if err != nil {
		return err
	}
	switch isOut := strings.TrimSpace(found) != ""; {
	case !isOut && build.Runtime != build.Release:
		fmt.Fprintf(out, "FAIL %s: expo.runtimeVersion is %s, but no such release is out, and a new native build is named after its own release, %s\n",
			patchrules.AppJSON, build.Runtime, build.Release)
		return errChecksFailed
	case !isOut:
		fmt.Fprintf(out, "patch: %s is not out yet and is a native build of its own, so everything may still change\n", tag)
		return nil
	}
	before, err := comparedAt(tag)
	if err != nil {
		return err
	}
	diff, err := git("-c", "core.quotePath=false", "diff", "--name-only", "-z", "--no-renames", tag, "HEAD")
	if err != nil {
		return err
	}
	broken, err := patchrules.Broken(splitNUL(diff), before, after)
	if err != nil {
		return err
	}
	if len(broken) == 0 {
		fmt.Fprintf(out, "patch: nothing since %s that phones with its build could not take\n", tag)
		return nil
	}
	for _, b := range broken {
		fmt.Fprintln(out, "FAIL "+b)
	}
	fmt.Fprintf(out, "Phones with the build of %s get this over the air. A patch release changes the native side only as a build of its own: "+
		"set expo.runtimeVersion to its version (RELEASING.md).\n", tag)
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
