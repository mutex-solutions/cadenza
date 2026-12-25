package patchrules

import (
	"encoding/json"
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

var migration = regexp.MustCompile(`^internal/infrastructure/persistence/sqlstore/schema/[^/]+/[^/]+\.sql$`)

// nativePackage matches a package entry of the lockfile that can bring native
// code: Expo's and React Native's.
var nativePackage = regexp.MustCompile(`(?m)^  '?((?:@expo/|expo|@react-native|react-native)[^:']*@[^:']+)'?:`)

// Version is one side of the change: the content of each Compared file, empty
// when it is not there.
type Version map[string]string

// Broken lists what in a change breaks the rules, one line each: files are the
// changed paths, before and after the two sides.
func Broken(files []string, before, after Version) ([]string, error) {
	var out []string
	for _, f := range files {
		switch {
		case migration.MatchString(f):
			out = append(out, f+": a database migration")
		case native.MatchString(f):
			out = append(out, f+": the phone app's native side")
		}
	}
	keys, err := appChanges(before[AppJSON], after[AppJSON])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", AppJSON, err)
	}
	for _, k := range keys {
		out = append(out, AppJSON+": expo."+k+" is part of the native app")
	}
	deps, err := dependencyChanges(before[PackageJSON], after[PackageJSON])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", PackageJSON, err)
	}
	for _, d := range deps {
		out = append(out, PackageJSON+": dependency "+d)
	}
	for _, p := range packageChanges(before[Lockfile], after[Lockfile]) {
		out = append(out, Lockfile+": "+p)
	}
	return out, nil
}

// appChanges are the keys of expo that differ. The version changes with every
// release and is no part of the native side.
func appChanges(before, after string) ([]string, error) {
	type app struct {
		Expo map[string]any `json:"expo"`
	}
	var a, b app
	if err := parseBoth(before, after, &a, &b); err != nil {
		return nil, err
	}
	delete(a.Expo, "version")
	delete(b.Expo, "version")
	return differing(a.Expo, b.Expo), nil
}

func dependencyChanges(before, after string) ([]string, error) {
	type pkg struct {
		Dependencies map[string]any `json:"dependencies"`
	}
	var a, b pkg
	if err := parseBoth(before, after, &a, &b); err != nil {
		return nil, err
	}
	return differing(a.Dependencies, b.Dependencies), nil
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

func packageChanges(before, after string) []string {
	a, b := nativePackages(before), nativePackages(after)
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
	return out
}

// nativePackages reads the "packages:" part, which lists each version once.
func nativePackages(lock string) map[string]bool {
	_, part, _ := strings.Cut(lock, "\npackages:\n")
	part, _, _ = strings.Cut(part, "\nsnapshots:\n")
	out := map[string]bool{}
	for _, m := range nativePackage.FindAllStringSubmatch(part, -1) {
		out[m[1]] = true
	}
	return out
}
