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
		{"docs only", []string{"README.md", "docs/self-hosting.md", "CONTRIBUTING.md", ".github/ISSUE_TEMPLATE/bug.md"}, Set{}},
		{"other workflows", []string{".github/workflows/bench.yml", ".github/workflows/ci-time.yml"}, Set{}},
		{"server code", []string{"internal/review/service.go"}, Set{Go: true}},
		{"generated agent guide", []string{"docs/cadenza.md"}, Set{Go: true}},
		{"baseline", []string{"scripts/size-baseline.txt"}, Set{Go: true}},
		{"agent CLI", []string{"internal/cli/cmd_setup.go"}, Set{Go: true, MacOS: true}},
		{"file preparation", []string{"internal/cli/prepare/image.go"}, Set{Go: true, MacOS: true}},
		{"OS-specific file", []string{"internal/review/lock_windows.go"}, Set{Go: true, MacOS: true}},
		{"OS-specific test", []string{"internal/files/path_unix_test.go"}, Set{Go: true, MacOS: true}},
		{"dependencies", []string{"go.sum"}, Set{Go: true, MacOS: true}},
		{"web app only", []string{"web/apps/web/src/main.tsx"}, Set{Web: true}},
		{"shared package", []string{"web/packages/core/src/sync.ts"}, Set{Web: true, Android: true}},
		{"lockfile", []string{"web/pnpm-lock.yaml"}, Set{Web: true, Android: true}},
		{"phone app", []string{"web/apps/android/app/index.tsx"}, Set{Web: true, Android: true}},
		{"phone e2e script", []string{"scripts/android-e2e.sh"}, Set{Go: true, Android: true}},
		{"phone workflow", []string{".github/workflows/android-e2e.yml"}, Set{Android: true}},
		{"image", []string{"Dockerfile"}, Set{Go: true, Web: true}},
		{"Makefile", []string{"Makefile"}, Set{Go: true, Web: true}},
		{"CI itself", []string{".github/workflows/ci.yml"}, All()},
		{"CI helpers", []string{"internal/devtools/changes/changes.go"}, All()},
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
	_, why := For([]string{"web/packages/core/b.ts", "web/packages/core/a.ts", "README.md"})
	want := map[Area][]string{
		Web:     {"web/packages/core/a.ts", "web/packages/core/b.ts"},
		Android: {"web/packages/core/a.ts", "web/packages/core/b.ts"},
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
