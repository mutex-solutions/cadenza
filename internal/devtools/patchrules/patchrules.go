package patchrules

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// AppJSON holds the phone app's versions, relative to the repository root.
const AppJSON = "client/apps/mobile/app.json"

// Side is what the official app's native build is made of: a hash for each
// part (client/apps/mobile/scripts/native-side.mjs).
type Side map[string]string

// ReadSide reads what native-side.mjs prints. A side without generated
// projects or without React Native would make everything look the same.
func ReadSide(text []byte) (Side, error) {
	var s Side
	if err := json.Unmarshal(text, &s); err != nil {
		return nil, fmt.Errorf("the native side: %w", err)
	}
	for _, part := range []string{"android/app/build.gradle", "ios/Podfile", "package react-native"} {
		if s[part] == "" {
			return nil, errors.New("the native side has no " + part + "; did Expo's projects change?")
		}
	}
	return s, nil
}

// Changed lists the parts that differ, one line each.
func Changed(before, after Side) []string {
	all := maps.Clone(before)
	maps.Copy(all, after)
	var out []string
	for _, part := range slices.Sorted(maps.Keys(all)) {
		b, isBefore := before[part]
		a, isAfter := after[part]
		switch {
		case !isBefore:
			out = append(out, part+" added")
		case !isAfter:
			out = append(out, part+" removed")
		case a != b:
			out = append(out, part+" changed")
		}
	}
	return out
}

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

var stable = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

// PreviousRelease is the tag of the last stable release before a version in
// its minor, or empty: a new minor is a store build of its own anyway.
func PreviousRelease(tags []string, version string) string {
	of := numbers("v" + version)
	var best []int
	for _, t := range tags {
		n := numbers(t)
		if n == nil || of == nil || !slices.Equal(n[:2], of[:2]) || n[2] >= of[2] {
			continue
		}
		if best == nil || cmp.Compare(n[2], best[2]) > 0 {
			best = n
		}
	}
	if best == nil {
		return ""
	}
	return fmt.Sprintf("v%d.%d.%d", best[0], best[1], best[2])
}

func numbers(tag string) []int {
	m := stable.FindStringSubmatch(strings.TrimSpace(tag))
	if m == nil {
		return nil
	}
	out := make([]int, 0, 3)
	for _, s := range m[1:] {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}
