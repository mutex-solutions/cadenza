package patchrules

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func base() Version {
	return Version{
		AppJSON:     `{"expo": {"version": "0.3.4", "runtimeVersion": "0.3.3", "ios": {"supportsTablet": true}}}`,
		PackageJSON: `{"dependencies": {"expo": "58.1.1"}, "devDependencies": {"jest": "30.5.2"}, "expo": {"autolinking": {"android": {"exclude": ["x"]}}}}`,
		Lockfile: "---\nlockfileVersion: '9.0'\n\npackages:\n\n  '@pnpm/exe@12.0.0':\n\nsnapshots:\n\n---\n" +
			"importers:\n\npackages:\n\n  expo@58.1.1:\n  exponential-backoff@3.0.0:\n  '@expo/cli@58.1.23':\n  left-pad@1.0.0:\n\nsnapshots:\n\n  expo@58.1.1:\n",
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
		},
		"native files": {
			files: []string{"client/apps/mobile/modules/cadenza-share/index.ts", "client/apps/mobile/app.config.js", "client/apps/mobile/modules/cadenza-share/README.md"},
			want:  []string{"modules/cadenza-share/index.ts: the phone", "app.config.js: the phone"},
		},
		"a permission and the runtime version": {
			files: []string{AppJSON},
			after: func(v Version) {
				v[AppJSON] = `{"expo": {"version": "0.3.5", "runtimeVersion": "0.3.5", "ios": {"supportsTablet": false}}}`
			},
		},
		"native files in a build of its own": {
			files: []string{"client/apps/mobile/modules/cadenza-share/index.ts", AppJSON},
			after: func(v Version) {
				v[AppJSON] = strings.Replace(strings.Replace(v[AppJSON], "0.3.4", "0.3.5", 1), `"runtimeVersion": "0.3.3"`, `"runtimeVersion": "0.3.5"`, 1)
			},
		},
		"a runtime version that is not the release's": {
			files: []string{AppJSON},
			after: func(v Version) {
				v[AppJSON] = `{"expo": {"version": "0.3.5", "runtimeVersion": "0.3.4"}}`
			},
			want: []string{"expo.runtimeVersion changes to 0.3.4"},
		},
		"a permission under the old runtime version": {
			files: []string{AppJSON},
			after: func(v Version) {
				v[AppJSON] = `{"expo": {"version": "0.3.5", "runtimeVersion": "0.3.3", "ios": {"supportsTablet": false}}}`
			},
			want: []string{"expo.ios"},
		},
		"a dependency of the app": {
			after: func(v Version) {
				v[PackageJSON] = `{"dependencies": {"expo": "58.1.1", "expo-camera": "1.0.0"}, "devDependencies": {"jest": "31.0.0"}, "expo": {"autolinking": {}}}`
			},
			want: []string{"dependency expo-camera", "expo.autolinking.android"},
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
		"JavaScript with a similar name": {
			after: func(v Version) { v[Lockfile] = strings.Replace(v[Lockfile], "backoff@3.0.0", "backoff@3.0.1", 1) },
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

// A lockfile the rules can't read would let everything through.
func TestReadsTheRepositorysLockfile(t *testing.T) {
	lock, err := os.ReadFile("../../../" + Lockfile)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for p := range nativePackages(string(lock)) {
		if strings.HasPrefix(p, "expo-modules-core@") || strings.HasPrefix(p, "react-native@") || strings.HasPrefix(p, "expo@") {
			found++
		}
	}
	if found != 3 {
		t.Errorf("found %d of expo, expo-modules-core and react-native", found)
	}
	after := base()
	after[Lockfile] = "packages:\n"
	if _, err := Broken(nil, base(), after); err == nil {
		t.Error("an unreadable lockfile passed")
	}
}

func TestFirstRelease(t *testing.T) {
	app := func(version, runtime string) string {
		return `{"expo": {"version": "` + version + `", "runtimeVersion": "` + runtime + `"}}`
	}
	for name, c := range map[string]struct{ before, after, want string }{
		"a patch":                                {app("0.3.4", "0.3.3"), app("0.3.5", "0.3.3"), "v0.3.3"},
		"a patch that names itself a new build":  {app("0.3.4", "0.3.3"), app("0.3.5", "0.3.5"), "v0.3.3"},
		"a new minor":                            {app("0.4.0", "0.4.0"), app("0.4.0", "0.4.0"), "v0.4.0"},
		"a new minor's versions set late":        {app("0.3.4", "0.3.3"), app("0.4.0", "0.4.0"), "v0.4.0"},
		"a new minor with the old runtime still": {app("0.4.0", "0.3.3"), app("0.4.0", "0.3.3"), "v0.4.0"},
		"no version":                             {app("next", "0.3.3"), app("next", "0.3.3"), ""},
		"the policy of before v0.3.4":            {`{"expo": {"version": "0.3.3", "runtimeVersion": {"policy": "appVersion"}}}`, app("0.3.4", "0.3.3"), ""},
	} {
		got, err := FirstRelease(c.before, c.after)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}
