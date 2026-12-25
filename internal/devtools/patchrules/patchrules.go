package patchrules

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// The files the rules read, relative to the repository root.
const (
	AppJSON     = "client/apps/mobile/app.json"
	PackageJSON = "client/apps/mobile/package.json"
	Lockfile    = "client/pnpm-lock.yaml"
)

// Compared are the files whose content decides, not that they changed.
var Compared = []string{AppJSON, PackageJSON, Lockfile}

// native matches files that end up in the native projects.
var native = regexp.MustCompile(`^client/apps/mobile/(?:app\.config\.js$|modules/|plugins/|assets/|certs/)`)

var prose = regexp.MustCompile(`\.md$`)

// nativePackage matches a package entry of the lockfile that can bring native
// code: Expo's and React Native's.
var nativePackage = regexp.MustCompile(`(?m)^  '?((?:@expo/[^:'@]*|expo(?:-[^:'@]*)?|@react-native[^:'@]*|react-native[^:'@]*)@[^:']+)'?:`)

// Version is one side of the change: the content of each Compared file, empty
// when it is not there.
type Version map[string]string

// Build is the native side a release names in its app.json.
type Build struct {
	Release string // the release's own version
	Runtime string // the release whose store build its phones have
}

// ReadBuild reads an app.json.
func ReadBuild(appJSON string) (Build, error) {
	var a struct {
		Expo struct {
			Version        string `json:"version"`
			RuntimeVersion string `json:"runtimeVersion"`
		} `json:"expo"`
	}
	if err := json.Unmarshal([]byte(appJSON), &a); err != nil {
		return Build{}, fmt.Errorf("%s: %w", AppJSON, err)
	}
	if a.Expo.Version == "" || a.Expo.RuntimeVersion == "" {
		return Build{}, fmt.Errorf("%s: expo.version and expo.runtimeVersion must both be set", AppJSON)
	}
	return Build{Release: a.Expo.Version, Runtime: a.Expo.RuntimeVersion}, nil
}

// Broken lists what phones with the store build of before could not take, one
// line each: files are the changed paths, before and after the two sides.
func Broken(files []string, before, after Version) ([]string, error) {
	keys, err := appChanges(before[AppJSON], after[AppJSON])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", AppJSON, err)
	}
	var out []string
	for _, f := range files {
		if native.MatchString(f) && !prose.MatchString(f) {
			out = append(out, f+": the phone app's native side")
		}
	}
	for _, k := range keys {
		out = append(out, AppJSON+": expo."+k+" is part of the native app")
	}
	deps, err := packageJSONChanges(before[PackageJSON], after[PackageJSON])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", PackageJSON, err)
	}
	for _, d := range deps {
		out = append(out, PackageJSON+": "+d)
	}
	locked, err := lockChanges(before[Lockfile], after[Lockfile])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Lockfile, err)
	}
	for _, p := range locked {
		out = append(out, Lockfile+": "+p)
	}
	return out, nil
}

// appChanges are the keys of expo that differ. The version changes with every
// release, and the runtime version is what chose the build to compare with.
func appChanges(before, after string) ([]string, error) {
	type app struct {
		Expo map[string]any `json:"expo"`
	}
	var a, b app
	if err := parseBoth(before, after, &a, &b); err != nil {
		return nil, err
	}
	for _, k := range []string{"version", "runtimeVersion"} {
		delete(a.Expo, k)
		delete(b.Expo, k)
	}
	return differing(a.Expo, b.Expo), nil
}

// packageJSONChanges are the app's dependencies that differ, and the native
// modules it is told to leave out.
func packageJSONChanges(before, after string) ([]string, error) {
	type pkg struct {
		Dependencies map[string]any `json:"dependencies"`
		Expo         struct {
			Autolinking map[string]any `json:"autolinking"`
		} `json:"expo"`
	}
	var a, b pkg
	if err := parseBoth(before, after, &a, &b); err != nil {
		return nil, err
	}
	var out []string
	for _, d := range differing(a.Dependencies, b.Dependencies) {
		out = append(out, "dependency "+d)
	}
	for _, k := range differing(a.Expo.Autolinking, b.Expo.Autolinking) {
		out = append(out, "expo.autolinking."+k+" decides what is in the native app")
	}
	return out, nil
}

func parseBoth(before, after string, a, b any) error {
	if err := json.Unmarshal([]byte(before), a); err != nil {
		return err
	}
	return json.Unmarshal([]byte(after), b)
}

func differing(a, b map[string]any) []string {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(keys)), func(k string) bool { return reflect.DeepEqual(a[k], b[k]) })
}

func lockChanges(before, after string) ([]string, error) {
	a, b := nativePackages(before), nativePackages(after)
	if len(a) == 0 || len(b) == 0 {
		return nil, errors.New("found no Expo or React Native package; did the file's format change?")
	}
	var out []string
	for _, p := range slices.Sorted(maps.Keys(b)) {
		if !a[p] {
			out = append(out, p+" added")
		}
	}
	for _, p := range slices.Sorted(maps.Keys(a)) {
		if !b[p] {
			out = append(out, p+" removed")
		}
	}
	return out, nil
}

// nativePackages reads the "packages:" part, which lists each version once.
// pnpm puts its own packages in a document before the workspace's.
func nativePackages(lock string) map[string]bool {
	_, part, _ := strings.Cut(lock[strings.LastIndex(lock, "\n---\n")+1:], "\npackages:\n")
	part, _, _ = strings.Cut(part, "\nsnapshots:\n")
	out := map[string]bool{}
	for _, m := range nativePackage.FindAllStringSubmatch(part, -1) {
		out[m[1]] = true
	}
	return out
}
