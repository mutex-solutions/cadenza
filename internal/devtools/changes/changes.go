package changes

import (
	"regexp"
	"sort"
	"strings"
)

// Area is a group of CI jobs that run together.
type Area string

// The areas, in the order they are printed.
const (
	// Go runs Go lint, tests (sharded), Postgres, S3, the e2e budgets,
	// cross-compiles, govulncheck, the server image and the web e2e (the
	// test guide in Playwright against the real server).
	Go Area = "go"
	// Web runs web lint, typecheck, tests and build, the server image
	// (which embeds the web app) and the web e2e.
	Web Area = "web"
	// Android builds the phone app (the Android release APK and the iOS
	// simulator build) and runs the Maestro e2e flow.
	Android Area = "android"
	// E2E runs the Maestro flow on the phone against the real server and
	// CLI: set by the phone app and by the API surface the phone and the
	// agents use.
	E2E Area = "e2e"
	// MacOS runs the Go tests on macOS: code whose behaviour depends on the
	// operating system (the agent CLI, its setup and file preparation).
	MacOS Area = "macos"
	// Docs builds the docs site (docs-site/) from docs/ and checks every
	// internal link in the Markdown and the built site.
	Docs Area = "docs"
)

// Areas lists every area.
var Areas = []Area{Go, Web, Android, E2E, MacOS, Docs}

// rule sets areas for every changed path its pattern matches.
type rule struct {
	pattern *regexp.Regexp
	areas   []Area
}

// noCI matches paths that need only the repository checks: prose, licence
// files, GitHub's issue and PR templates, and workflows that are not part of
// CI (each runs on its own when it changes). Generated prose (the agent guide)
// and Markdown test data (golden files) are not prose here.
var noCI = regexp.MustCompile(`^(?:` +
	`.*\.md|LICENSE|NOTICE|\.editorconfig|\.gitleaks\.toml|` +
	`\.claude-plugin/.*|` +
	`\.github/ISSUE_TEMPLATE/.*|\.github/dependabot\.yml|` +
	`\.github/workflows/(?:bench|bundle-size|gitleaks|ci-health|release|android-release|android-firebase|android-play|ios-testflight)\.yml` +
	`)$`)

// generated matches files cadenza-gen writes: hand edits to them must meet
// the generated-files check in the Go lint.
var generated = regexp.MustCompile(`^(?:docs/cadenza\.md|docs/reference/(?:cli|mcp-tools|api|errors|templates|configuration|agent-guide)\.md|` +
	`internal/guide/.*|skills/cadenza/SKILL\.md|client/packages/app-transport/src/api\.gen\.ts)$`)

// docs matches the docs site's sources: the Markdown and images under docs/,
// the README it links from, the site itself and its workflows. Prose there
// still builds the site and checks its links.
var docs = regexp.MustCompile(`^docs/|^docs-site/|^README\.md$|^\.github/workflows/docs(?:-deploy)?\.yml$`)

// rules are checked in full for every path: a path sets the union of the
// areas of the rules it matches. A path that matches neither noCI nor any
// rule (a new folder, an install script, go.work) runs everything: CI
// errs towards checking too much.
var rules = []rule{
	// The CI workflow itself and its helpers: everything, so a change to
	// how CI selects jobs is proven on every job.
	{regexp.MustCompile(`^\.github/workflows/ci\.yml$|^\.github/actions/|^cmd/cadenza-check/|^internal/devtools/`), Areas},
	{regexp.MustCompile(`^(cmd|internal)/|\.go$|^go\.(mod|sum)$|^\.golangci\.yml$|^\.goreleaser\.yml$`), []Area{Go}},
	// Inputs of Go checks that live outside the Go folders: generated files,
	// baselines, the licence policy, the flaky-test list, test weights.
	// Generated reference pages are docs too.
	{generated, []Area{Go}},
	{docs, []Area{Docs}},
	{regexp.MustCompile(`^scripts/|^Makefile$`), []Area{Go}},
	{regexp.MustCompile(`^Dockerfile$|^\.dockerignore$`), []Area{Go, Web}},
	{regexp.MustCompile(`^client/|^Makefile$`), []Area{Web}},
	// The phone app, the packages it uses, and the workspace files at the
	// root of client/ (lockfile, Node version, shared configs, budgets).
	{regexp.MustCompile(`^client/apps/mobile/|^client/packages/|^client/tools/bundle-size/|^client/[^/]+$`), []Area{Android, E2E}},
	{regexp.MustCompile(`^scripts/android-e2e\.sh$|^\.github/workflows/(android(-e2e)?|ios)\.yml$`), []Area{Android, E2E}},
	// The API the phone and the agents call: the phone flow runs on it too,
	// until the merge queue (which runs the flow for every Go change) is on.
	{regexp.MustCompile(`^internal/(spec|adapters/httpapi|mcptools)/`), []Area{E2E}},
	// Code that behaves differently per operating system, the packages the
	// CLI is built from, and dependency changes, which can bring in code
	// that does.
	{regexp.MustCompile(`^internal/(cli|bench/harness|infrastructure/blob/diskblob|media|kernel|spec|template|mcptools|guide)/|^cmd/cadenza/|^go\.(mod|sum)$`), []Area{MacOS}},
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

// areasOf returns the areas one path sets, without duplicates: none for a
// path that needs no CI, every area for a path no rule knows.
func areasOf(path string) []Area {
	if noCI.MatchString(path) && !generated.MatchString(path) && !strings.Contains(path, "testdata/") {
		if docs.MatchString(path) {
			return []Area{Docs}
		}
		return nil
	}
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
	if len(out) == 0 {
		return Areas
	}
	return out
}
