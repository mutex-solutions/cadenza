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
	// Go runs Go lint, tests, Postgres, S3, the e2e budgets, cross-compiles,
	// govulncheck, the server image and the web e2e.
	Go Area = "go"
	// Web runs web lint, typecheck, tests and build, the server image
	// (which embeds the web app) and the web e2e.
	Web Area = "web"
	// UI checks seeded screens in Chromium at phone and desktop widths.
	UI Area = "ui"
	// Android builds the phone app (the Android release APK) and runs the Maestro e2e flow.
	Android Area = "android"
	// E2E runs the Maestro flow on the phone against the real server and CLI.
	E2E Area = "e2e"
	// Docs checks docs/: links and anchors, the frontmatter and sidebar the
	// company site reads, and names that match the code.
	Docs Area = "docs"
)

// Areas lists every area.
var Areas = []Area{Go, Web, UI, Android, E2E, Docs}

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
	`\.github/ISSUE_TEMPLATE/.*|\.github/dependabot\.yml|\.github/tools/firebase-tools/.*|scripts/sign-(?:android|ios)\.sh|` +
	`\.github/workflows/(?:bench|bundle-size|gitleaks|ci-health|release|android-release|android-firebase|android-play|ios|ios-dev|ios-testflight|macos|ota|phone-release|e2e-together|windows-installer|windows-cli)\.yml` +
	`)$`)

// generated matches files cadenza-gen writes: hand edits to them must meet
// the generated-files check in the Go lint.
var generated = regexp.MustCompile(`^(?:docs/cadenza\.md|docs/reference/(?:cli|mcp-tools|api|errors|templates|configuration|agent-guide)\.md|docs/reference/reference\.json|` +
	`internal/guide/.*|skills/cadenza/SKILL\.md|client/packages/app-transport/src/api(?:\.later)?\.gen\.ts)$`)

// docs matches the user docs: the Markdown and images under docs/ (which the
// company site publishes) and the README that links into them. Prose there
// still gets its links and sidebar checked.
var docs = regexp.MustCompile(`^docs/|^README\.md$`)

// rules are checked in full for every path: a path sets the union of the
// areas of the rules it matches. A path that matches neither noCI nor any
// rule (a new folder, an install script, go.work) runs everything: CI
// errs towards checking too much.
var rules = []rule{
	// The CI workflow itself and its helpers: everything, so a change to
	// how CI selects jobs is proven on every job.
	{regexp.MustCompile(`^\.github/workflows/ci\.yml$|^\.github/actions/|^cmd/cadenza-check/|^internal/devtools/`), Areas},
	// The Pages check serves the web app with this wrangler.
	{regexp.MustCompile(`^\.github/tools/wrangler/`), []Area{Web}},
	{regexp.MustCompile(`^(cmd|internal)/|\.go$|^go\.(mod|sum)$|^\.golangci\.yml$|^\.goreleaser\.yml$`), []Area{Go}},
	// Inputs of Go checks that live outside the Go folders.
	{generated, []Area{Go}},
	{docs, []Area{Docs}},
	{regexp.MustCompile(`^scripts/|^Makefile$`), []Area{Go}},
	// The web app shows it. The phone app has a list of its own.
	{regexp.MustCompile(`^THIRD_PARTY_LICENSES$`), []Area{Go, Web}},
	// The vulnerability scan: Go tests hold its rules, and Go or Web makes it
	// scan the images too.
	{regexp.MustCompile(`^\.github/workflows/security-scan\.yml$|^\.trivyignore\.yaml$`), []Area{Go}},
	{regexp.MustCompile(`^(web\.)?Dockerfile$|^\.dockerignore$`), []Area{Go, Web}},
	{regexp.MustCompile(`^client/|^Makefile$`), []Area{Web, UI}},
	// The owner's side of keys for agents: internal/e2e/keys runs it.
	{regexp.MustCompile(`^client/(apps/web/src/features/keys|packages/key-card|packages/app-state/src/keys|packages/app-transport)/|^client/packages/strings/src/screens/agentKeys\.ts$`), []Area{Go}},
	{regexp.MustCompile(`^tools/mockdata/`), []Area{Go, UI}},
	{regexp.MustCompile(`^internal/app/(server|publicpages)\.go$`), []Area{UI}},
	{regexp.MustCompile(`^internal/(spec|template|adapters/(httpapi|specmap|publicpage|webapp))/`), []Area{UI}},
	// The phone app, the packages it uses, and the workspace files at the
	// root of client/ (lockfile, Node version, shared configs, budgets).
	{regexp.MustCompile(`^client/apps/mobile/|^client/packages/|^client/tools/bundle-size/|^client/[^/]+$`), []Area{Android, E2E}},
	{regexp.MustCompile(`^scripts/android-e2e\.sh$|^\.github/workflows/android(-e2e)?\.yml$`), []Area{Android, E2E}},
	// The API the phone and the agents call.
	{regexp.MustCompile(`^internal/(spec|adapters/httpapi|mcptools)/`), []Area{E2E}},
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
