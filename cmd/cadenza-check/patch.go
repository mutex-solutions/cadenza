package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

// runPatch checks HEAD's runtime version in both directions: phones with the
// store build it names can take HEAD over the air, and a build of its own has
// a native change (RELEASING.md). It compares with a release's tag and not
// with a branch: releases are squashed onto their branch, so a common ancestor
// can be older than the last releases.
func runPatch(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("patch", flag.ContinueOnError)
	if err := fl.Parse(args); err != nil {
		return err
	}
	build, err := buildAt("HEAD")
	if err != nil {
		return err
	}
	list, err := git("tag", "--list", "v*")
	if err != nil {
		return err
	}
	tags := strings.Fields(list)
	if tag := "v" + build.Runtime; slices.Contains(tags, tag) {
		return checkSameNative(tag, out)
	}
	if build.Runtime != build.Release {
		fmt.Fprintf(out, "FAIL %s: expo.runtimeVersion is %s, but no such release is out, and a new native build is named after its own release, %s\n",
			patchrules.AppJSON, build.Runtime, build.Release)
		return errChecksFailed
	}
	last := patchrules.PreviousRelease(tags, build.Release)
	if last == "" {
		fmt.Fprintf(out, "patch: v%s starts a minor and is a native build of its own, so everything may still change\n", build.Release)
		return nil
	}
	return checkOwnBuild(build.Release, last, out)
}

// checkSameNative fails when phones with the build of tag could not take HEAD.
func checkSameNative(tag string, out io.Writer) error {
	changed, err := changedSince(tag)
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		fmt.Fprintf(out, "patch: nothing since %s that phones with its build could not take\n", tag)
		return nil
	}
	for _, c := range changed {
		fmt.Fprintln(out, "FAIL the phone app's native side: "+c)
	}
	fmt.Fprintf(out, "Phones with the build of %s get this over the air. A patch release changes the native side only as a build of its own: "+
		"set expo.runtimeVersion to its version (RELEASING.md).\n", tag)
	return errChecksFailed
}

// checkOwnBuild fails when a release names a new native build although its
// native side is the one of the release before it, last.
func checkOwnBuild(release, last string, out io.Writer) error {
	before, err := buildAt(last)
	if err != nil {
		return err
	}
	changed, err := changedSince(last)
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		fmt.Fprintf(out, "FAIL %s: expo.runtimeVersion is new, %s, but nothing native changed since %s. "+
			"Set it back to %s, or phones with that build wait for the stores (RELEASING.md).\n", patchrules.AppJSON, release, last, before.Runtime)
		return errChecksFailed
	}
	fmt.Fprintf(out, "patch: v%s is a native build of its own. Since %s:\n", release, last)
	for _, c := range changed {
		fmt.Fprintln(out, "  "+c)
	}
	return nil
}

func buildAt(commit string) (patchrules.Build, error) {
	text, err := git("show", commit+":"+patchrules.AppJSON)
	if err != nil {
		return patchrules.Build{}, err
	}
	return patchrules.ReadBuild(text)
}

func changedSince(tag string) ([]string, error) {
	before, after, err := nativeSides(tag, "HEAD")
	if err != nil {
		return nil, err
	}
	return patchrules.Changed(before, after), nil
}
