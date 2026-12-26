package patchrules

import (
	"slices"
	"strings"
	"testing"
)

func TestChanged(t *testing.T) {
	before := Side{"android/app/build.gradle": "1", "package expo-camera": "1", "package react-native": "1"}
	after := Side{"android/app/build.gradle": "2", "package expo-asset": "1", "package react-native": "1"}
	want := []string{"android/app/build.gradle changed", "package expo-asset added", "package expo-camera removed"}
	if got := Changed(before, after); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := Changed(before, before); len(got) != 0 {
		t.Errorf("the same side differs: %q", got)
	}
}

// Two sides that both lack the native projects would look the same and let
// every change through.
func TestReadSideNeedsTheNativeProjects(t *testing.T) {
	const whole = `{"android/app/build.gradle": "1", "ios/Podfile": "2", "package react-native": "3"}`
	if s, err := ReadSide([]byte(whole)); err != nil || len(s) != 3 {
		t.Errorf("%v, %v", s, err)
	}
	for _, part := range []string{"android/app/build.gradle", "ios/Podfile", "package react-native"} {
		if _, err := ReadSide([]byte(strings.Replace(whole, part, "other", 1))); err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("without %s: error = %v", part, err)
		}
	}
	if _, err := ReadSide([]byte("not JSON")); err == nil {
		t.Error("text that is no JSON passed")
	}
}

func TestReadBuild(t *testing.T) {
	got, err := ReadBuild(`{"expo": {"version": "0.3.5", "runtimeVersion": "0.3.3"}}`)
	if want := (Build{Release: "0.3.5", Runtime: "0.3.3"}); got != want || err != nil {
		t.Errorf("%+v, %v; want %+v", got, err, want)
	}
	for _, app := range []string{`{`, `{"expo": {"version": "0.3.5"}}`, `{"expo": {"runtimeVersion": "0.3.5"}}`, `{"expo": {"version": "0.3.3", "runtimeVersion": {"policy": "appVersion"}}}`} {
		if _, err := ReadBuild(app); err == nil || !strings.Contains(err.Error(), AppJSON) {
			t.Errorf("%s: error = %v", app, err)
		}
	}
}

func TestPreviousRelease(t *testing.T) {
	tags := []string{"v0.2.11", "v0.3.9", "v0.3.10", "v0.3.11-rc.1", "v0.3.12", "v0.4.0", "nightly"}
	for version, want := range map[string]string{
		"0.3.11": "v0.3.10", // by number, not by letter, and no candidate
		"0.3.9":  "",
		"0.5.0":  "",
		"0.4.1":  "v0.4.0",
	} {
		if got := PreviousRelease(tags, version); got != want {
			t.Errorf("before %s: %q, want %q", version, got, want)
		}
	}
}
