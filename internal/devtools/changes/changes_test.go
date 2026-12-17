package changes

import (
	"reflect"
	"testing"
)

func TestFor(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
		want  Set
	}{
		{"nothing", nil, Set{}},
		{"prose only", []string{"CONTRIBUTING.md", "client/README.md", "LICENSE", "NOTICE", ".github/ISSUE_TEMPLATE/bug.md", ".github/pull_request_template.md"}, Set{}},
		{"docs pages", []string{"README.md", "docs/self-hosting.md", "docs/use/answer-a-question.md"}, Set{Docs: true}},
		{"docs images and site", []string{"docs/images/quickstart-library.webp", "docs/meta.json", "docs-site/app/layout.tsx", ".github/workflows/docs.yml"}, Set{Docs: true}},
		{"generated reference", []string{"docs/reference/cli.md"}, Set{Go: true, Docs: true}},
		{"hand-written reference", []string{"docs/reference/limits.md"}, Set{Docs: true}},
		{"workflows outside CI", []string{".github/workflows/bench.yml", ".github/workflows/ci-health.yml", ".github/workflows/release.yml", ".github/workflows/android-release.yml", ".github/workflows/ios-testflight.yml"}, Set{}},
		{"server code", []string{"internal/review/service.go"}, Set{Go: true}},
		{"generated agent guide", []string{"docs/cadenza.md"}, Set{Go: true, Docs: true}},
		{"generated skill", []string{"internal/guide/SKILL.md"}, Set{Go: true, MacOS: true}},
		{"generated plugin skill", []string{"skills/cadenza/SKILL.md"}, Set{Go: true}},
		{"Claude plugin manifest", []string{".claude-plugin/plugin.json"}, Set{}},
		{"generated API types", []string{"client/packages/app-transport/src/api.gen.ts"}, Set{Go: true, Web: true, Android: true, E2E: true}},
		{"golden Markdown", []string{"internal/cli/testdata/setup/plain.cadenza.md"}, Set{Go: true, MacOS: true}},
		{"baseline", []string{"scripts/size-baseline.txt"}, Set{Go: true}},
		{"agent CLI", []string{"internal/cli/cmd_setup.go"}, Set{Go: true, MacOS: true}},
		{"file preparation", []string{"internal/cli/prepare/image.go"}, Set{Go: true, MacOS: true}},
		{"code built into the CLI", []string{"internal/kernel/ids.go", "internal/media/limits.go", "internal/template/render.go"}, Set{Go: true, MacOS: true}},
		{"OS-specific file", []string{"internal/review/lock_windows.go"}, Set{Go: true, MacOS: true}},
		{"OS-specific test", []string{"internal/usecase/files/path_unix_test.go"}, Set{Go: true, MacOS: true}},
		{"dependencies", []string{"go.sum"}, Set{Go: true, MacOS: true}},
		{"API spec", []string{"internal/spec/commands.go"}, Set{Go: true, E2E: true, MacOS: true}},
		{"HTTP API", []string{"internal/adapters/httpapi/threads.go"}, Set{Go: true, E2E: true}},
		{"MCP tools", []string{"internal/mcptools/tools.go"}, Set{Go: true, E2E: true, MacOS: true}},
		{"web app only", []string{"client/apps/web/src/main.tsx"}, Set{Web: true}},
		{"shared package", []string{"client/packages/core/src/sync.ts"}, Set{Web: true, Android: true, E2E: true}},
		{"lockfile", []string{"client/pnpm-lock.yaml"}, Set{Web: true, Android: true, E2E: true}},
		{"phone app", []string{"client/apps/mobile/app/index.tsx"}, Set{Web: true, Android: true, E2E: true}},
		{"phone e2e script", []string{"scripts/android-e2e.sh"}, Set{Go: true, Android: true, E2E: true}},
		{"phone workflow", []string{".github/workflows/android-e2e.yml"}, Set{Android: true, E2E: true}},
		{"image", []string{"Dockerfile"}, Set{Go: true, Web: true}},
		{"Makefile", []string{"Makefile"}, Set{Go: true, Web: true}},
		{"CI itself", []string{".github/workflows/ci.yml"}, All()},
		{"CI helpers", []string{"internal/devtools/changes/changes.go"}, All()},
		// Anything no rule knows runs everything.
		{"go.work", []string{"go.work"}, All()},
		{"new top-level folder", []string{"proto/cadenza.proto"}, All()},
		{"iOS app", []string{"ios/App/AppDelegate.swift"}, All()},
		{"install script", []string{"install.sh"}, All()},
		{"deployment", []string{"deploy/docker-compose.yml"}, All()},
		{"unknown workflow", []string{".github/workflows/new.yml"}, All()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := For(c.paths)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("For(%v) = %v, want %v", c.paths, got, c.want)
			}
		})
	}
}

func TestForSaysWhy(t *testing.T) {
	_, why := For([]string{"client/packages/core/b.ts", "client/packages/core/a.ts", "CONTRIBUTING.md"})
	want := map[Area][]string{
		Web:     {"client/packages/core/a.ts", "client/packages/core/b.ts"},
		Android: {"client/packages/core/a.ts", "client/packages/core/b.ts"},
		E2E:     {"client/packages/core/a.ts", "client/packages/core/b.ts"},
	}
	if !reflect.DeepEqual(why, want) {
		t.Fatalf("why = %v, want %v", why, want)
	}
}

func TestAllHasEveryArea(t *testing.T) {
	all := All()
	for _, a := range Areas {
		if !all[a] {
			t.Errorf("All() lacks %s", a)
		}
	}
}
