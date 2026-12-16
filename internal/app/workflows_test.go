package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Release-chain hardening: every workflow action is pinned to a full commit
// SHA, and the release-triggered deploy/publish workflows check their tag
// against the triggering commit before using it.
func TestWorkflowsPinActions(t *testing.T) {
	sha := regexp.MustCompile(`^[0-9a-f]{40}$`)
	for _, root := range []string{"../../.github/workflows", "../../.github/actions"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".yml") {
				return err
			}
			for _, ref := range actionRefs(t, path) {
				at := strings.LastIndexByte(ref, '@')
				if at < 0 || !sha.MatchString(ref[at+1:]) {
					t.Errorf("%s: action %q is not pinned to a full commit SHA", path, ref)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func actionRefs(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	pin := regexp.MustCompile(`^(?:- )?uses:\s+([^#\s]+)`)
	for _, line := range strings.Split(string(body), "\n") {
		m := pin.FindStringSubmatch(strings.TrimSpace(line))
		if m != nil && !strings.HasPrefix(m[1], "./") {
			refs = append(refs, m[1])
		}
	}
	return refs
}

func TestReleaseWorkflowsValidateTheirTags(t *testing.T) {
	dir := "../../.github/workflows"
	for _, name := range []string{"deploy-hosted.yml", "android-release.yml", "android-firebase.yml", "android-play.yml", "ios-testflight.yml"} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if !strings.Contains(text, "scripts/check-release-tag.sh") || !strings.Contains(text, "EXPECTED_SHA") {
			t.Errorf("%s must validate its tag against the triggering commit", name)
		}
	}
	release, err := os.ReadFile(filepath.Join(dir, "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(release), "scripts/check-action-pins.sh") {
		t.Error("release.yml must check that workflow actions stay pinned")
	}
}
