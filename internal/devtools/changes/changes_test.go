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
		{"docs pages", []string{"README.md", "docs/release-notes/v0.2.md", "docs/maintainers/benchmarks.md"}, Set{Docs: true}},
		{"docs data", []string{"docs/release-notes/v0.2.9.md", "docs/README.md"}, Set{Docs: true}},
		{"generated reference", []string{"docs/reference/cli.md"}, Set{Go: true, Docs: true}},
		{"workflows outside CI", []string{".github/workflows/bench.yml", ".github/workflows/ci-health.yml", ".github/workflows/release.yml", ".github/workflows/android-release.yml", ".github/workflows/ios-testflight.yml", ".github/workflows/ios.yml", ".github/workflows/ios-dev.yml", ".github/workflows/macos.yml", ".github/workflows/ota.yml", ".github/workflows/phone-release.yml", ".github/workflows/e2e-together.yml", ".github/workflows/windows-installer.yml", ".github/workflows/windows-cli.yml"}, Set{}},
		{"release tools", []string{".github/tools/firebase-tools/package-lock.json", "scripts/sign-android.sh", "scripts/sign-ios.sh"}, Set{}},
		{"the wrangler of the Pages check", []string{".github/tools/wrangler/package-lock.json"}, Set{Web: true}},
		{"server code", []string{"internal/review/service.go"}, Set{Go: true}},
		{"generated agent guide", []string{"docs/cadenza.md"}, Set{Go: true, Docs: true}},
		{"generated skill", []string{"internal/guide/SKILL.md"}, Set{Go: true}},
		{"generated plugin skill", []string{"skills/cadenza/SKILL.md"}, Set{Go: true}},
		{"Claude plugin manifest", []string{".claude-plugin/plugin.json"}, Set{}},
		{"generated API types", []string{"client/packages/app-transport/src/api.gen.ts"}, Set{Go: true, Web: true, UI: true, Android: true, E2E: true}},
		{"generated API addresses", []string{"client/packages/app-transport/src/api.later.gen.ts"}, Set{Go: true, Web: true, UI: true, Android: true, E2E: true}},
		{"golden Markdown", []string{"internal/cli/testdata/setup/plain.cadenza.md"}, Set{Go: true}},
		{"baseline", []string{"scripts/size-baseline.txt"}, Set{Go: true}},
		{"agent CLI", []string{"internal/cli/cmd_setup.go"}, Set{Go: true}},
		{"file preparation", []string{"internal/cli/prepare/image.go"}, Set{Go: true}},
		{"code built into the CLI", []string{"internal/kernel/ids.go", "internal/media/limits.go", "internal/template/render.go"}, Set{Go: true, UI: true}},
		{"OS-specific file", []string{"internal/review/lock_windows.go"}, Set{Go: true}},
		{"OS-specific test", []string{"internal/usecase/files/path_unix_test.go"}, Set{Go: true}},
		{"dependencies", []string{"go.sum"}, Set{Go: true}},
		{"API spec", []string{"internal/spec/commands.go"}, Set{Go: true, UI: true, E2E: true}},
		{"HTTP API", []string{"internal/adapters/httpapi/threads.go"}, Set{Go: true, UI: true, E2E: true}},
		{"MCP tools", []string{"internal/mcptools/tools.go"}, Set{Go: true, E2E: true}},
		{"embedded UI", []string{"internal/adapters/webapp/serve.go"}, Set{Go: true, UI: true}},
		{"UI routing", []string{"internal/app/server.go"}, Set{Go: true, UI: true}},
		{"mock world", []string{"tools/mockdata/worlds/default.json"}, Set{Go: true, UI: true}},
		{"mock command", []string{"tools/mockdata/main.go"}, Set{Go: true, UI: true}},
		{"web app only", []string{"client/apps/web/src/main.tsx"}, Set{Web: true, UI: true}},
		{"web keys", []string{"client/apps/web/src/features/keys/pinStore.ts"}, Set{Web: true, UI: true}},
		{"key examples", []string{"client/packages/key-card/src/testdata/vectors.json"}, Set{Go: true, Web: true, UI: true, Android: true, E2E: true}},
		{"words of keys", []string{"client/packages/strings/src/screens/agentKeys.ts"}, Set{Web: true, UI: true, Android: true, E2E: true}},
		{"shared package", []string{"client/packages/core/src/sync.ts"}, Set{Web: true, UI: true, Android: true, E2E: true}},
		{"lockfile", []string{"client/pnpm-lock.yaml"}, Set{Web: true, UI: true, Android: true, E2E: true}},
		{"phone app", []string{"client/apps/mobile/app/index.tsx"}, Set{Web: true, UI: true, Android: true, E2E: true}},
		{"phone e2e script", []string{"scripts/android-e2e.sh"}, Set{Go: true, Android: true, E2E: true}},
		{"phone workflow", []string{".github/workflows/android-e2e.yml"}, Set{Android: true, E2E: true}},
		{"vulnerability scan", []string{".github/workflows/security-scan.yml", ".trivyignore.yaml"}, Set{Go: true}},
		{"image", []string{"Dockerfile"}, Set{Go: true, Web: true}},
		{"web image", []string{"web.Dockerfile"}, Set{Go: true, Web: true}},
		{"licences the web app shows", []string{"THIRD_PARTY_LICENSES"}, Set{Go: true, Web: true}},
		{"licences the phone app shows", []string{"client/apps/mobile/assets/licences.txt"}, Set{Web: true, UI: true, Android: true, E2E: true}},
		{"Makefile", []string{"Makefile"}, Set{Go: true, Web: true, UI: true}},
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
		UI:      {"client/packages/core/a.ts", "client/packages/core/b.ts"},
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
