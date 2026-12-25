package patchrules

import (
	"slices"
	"strings"
	"testing"
)

func base() Version {
	return Version{
		AppJSON:     `{"expo": {"version": "0.3.4", "runtimeVersion": "0.3.3", "ios": {"supportsTablet": true}}}`,
		PackageJSON: `{"dependencies": {"expo": "58.1.1"}, "devDependencies": {"jest": "30.5.2"}}`,
		Lockfile:    "importers:\n\npackages:\n\n  expo@58.1.1:\n  '@expo/cli@58.1.23':\n  left-pad@1.0.0:\n\nsnapshots:\n\n  expo@58.1.1:\n",
	}
}

func TestBroken(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		after func(Version)
		want  []string // a part of each line
	}{
		"a fix with its version": {
			files: []string{"internal/usecase/library/library.go", "client/apps/mobile/src/app/Home.tsx", AppJSON, "CHANGELOG.md"},
			after: func(v Version) { v[AppJSON] = strings.Replace(v[AppJSON], "0.3.4", "0.3.5", 1) },
		},
		"a migration": {
			files: []string{"internal/infrastructure/persistence/sqlstore/schema/sqlite/0039_x.sql", "internal/infrastructure/persistence/sqlstore/queries/x.sql"},
			want:  []string{"0039_x.sql: a database migration"},
		},
		"native files": {
			files: []string{"client/apps/mobile/modules/cadenza-share/index.ts", "client/apps/mobile/app.config.js"},
			want:  []string{"modules/cadenza-share/index.ts: the phone", "app.config.js: the phone"},
		},
		"a permission and the runtime version": {
			files: []string{AppJSON},
			after: func(v Version) {
				v[AppJSON] = `{"expo": {"version": "0.3.5", "runtimeVersion": "0.3.5", "ios": {"supportsTablet": false}}}`
			},
			want: []string{"expo.ios", "expo.runtimeVersion"},
		},
		"a dependency of the app": {
			after: func(v Version) {
				v[PackageJSON] = `{"dependencies": {"expo": "58.1.1", "expo-camera": "1.0.0"}, "devDependencies": {"jest": "31.0.0"}}`
			},
			want: []string{"dependency expo-camera"},
		},
		"an Expo package through another one": {
			after: func(v Version) {
				v[Lockfile] = strings.Replace(v[Lockfile], "@expo/cli@58.1.23", "@expo/cli@58.1.24", 1)
			},
			want: []string{"@expo/cli@58.1.24 added", "@expo/cli@58.1.23 removed"},
		},
		"another package": {
			after: func(v Version) { v[Lockfile] = strings.Replace(v[Lockfile], "left-pad@1.0.0", "left-pad@1.0.1", 1) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			after := base()
			if c.after != nil {
				c.after(after)
			}
			got, err := Broken(c.files, base(), after)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.EqualFunc(got, c.want, strings.Contains) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestBrokenNeedsReadableFiles(t *testing.T) {
	after := base()
	after[AppJSON] = "{"
	if _, err := Broken(nil, base(), after); err == nil || !strings.Contains(err.Error(), AppJSON) {
		t.Errorf("error = %v", err)
	}
}
