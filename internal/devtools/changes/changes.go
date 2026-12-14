// Package changes decides which parts of CI a change needs (ADR-0019: only
// run what changed). It maps the paths a pull request touches to areas; the
// CI workflow runs the jobs of each area that is set. The command is
// `cadenza-check changes`.
package changes

import (
	"regexp"
	"sort"
)

// Area is a group of CI jobs that run together.
type Area string

// The areas, in the order they are printed.
const (
	// Go runs Go lint, tests (sharded), Postgres, S3, the e2e budgets,
	// cross-compiles, govulncheck and the server image.
	Go Area = "go"
	// Web runs web lint, typecheck, tests and build, and the server image
	// (which embeds the web app).
	Web Area = "web"
	// Android builds the release APK and runs the Maestro e2e flow.
	Android Area = "android"
	// MacOS runs the Go tests on macOS: code whose behaviour depends on the
	// operating system (the agent CLI, its setup and file preparation).
	MacOS Area = "macos"
)

// Areas lists every area.
var Areas = []Area{Go, Web, Android, MacOS}

// rule sets areas for every changed path its pattern matches.
type rule struct {
	pattern *regexp.Regexp
	areas   []Area
}

// rules are checked in full for every path: a path sets the union of the
// areas of the rules it matches. A path no rule matches (documentation,
// licence files, issue templates) runs only the repository checks.
var rules = []rule{
	// The CI workflow itself and its helpers: everything, so a change to
	// how CI selects jobs is proven on every job.
	{regexp.MustCompile(`^\.github/workflows/ci\.yml$|^\.github/actions/|^cmd/cadenza-check/|^internal/devtools/`), Areas},
	{regexp.MustCompile(`^(cmd|internal)/|\.go$|^go\.(mod|sum)$|^\.golangci\.yml$|^\.goreleaser\.yml$`), []Area{Go}},
	// Inputs of Go checks that live outside the Go folders: generated docs,
	// baselines, the licence policy, the flaky-test list, test weights.
	{regexp.MustCompile(`^docs/cadenza\.md$|^scripts/|^Makefile$`), []Area{Go}},
	{regexp.MustCompile(`^Dockerfile$|^\.dockerignore$`), []Area{Go, Web}},
	{regexp.MustCompile(`^web/|^Makefile$`), []Area{Web}},
	// The phone app, the packages it uses, and the workspace files at the
	// root of web/ (lockfile, Node version, shared configs, budgets).
	{regexp.MustCompile(`^web/apps/android/|^web/packages/|^web/tools/bundle-size/|^web/[^/]+$`), []Area{Android}},
	{regexp.MustCompile(`^scripts/android-e2e\.sh$|^\.github/workflows/android(-e2e)?\.yml$`), []Area{Android}},
	// Code that behaves differently per operating system, and dependency
	// changes, which can bring in code that does.
	{regexp.MustCompile(`^internal/cli/|^cmd/cadenza/|^internal/bench/harness/|^internal/adapter/diskblob/|^go\.(mod|sum)$`), []Area{MacOS}},
	{regexp.MustCompile(`_(darwin|windows|unix|linux|other|bsd)(_test)?\.go$`), []Area{MacOS}},
}

// Set is the areas a change needs.
type Set map[Area]bool

// All is the set with every area, for runs that must check everything
// (pushes to main, nightly runs).
func All() Set {
	s := Set{}
	for _, a := range Areas {
		s[a] = true
	}
	return s
}

// For returns the areas the changed paths need, and for each area the
// paths that set it, so the CI log can say why a job ran.
func For(paths []string) (Set, map[Area][]string) {
	s := Set{}
	why := map[Area][]string{}
	for _, p := range paths {
		for _, a := range areasOf(p) {
			s[a] = true
			why[a] = append(why[a], p)
		}
	}
	for _, ps := range why {
		sort.Strings(ps)
	}
	return s, why
}

// areasOf returns the areas one path sets, without duplicates.
func areasOf(path string) []Area {
	seen := Set{}
	var out []Area
	for _, r := range rules {
		if !r.pattern.MatchString(path) {
			continue
		}
		for _, a := range r.areas {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}
