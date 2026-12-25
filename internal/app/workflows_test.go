// These tests check the release workflows' trust boundaries and publication order.
package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readWorkflow(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("../../.github/workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func requireAll(t *testing.T, name, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
}

var jobKey = regexp.MustCompile(`(?m)^  ([a-z][a-z0-9_-]*):.*\n`)

// workflowJobs splits a workflow into its jobs by name, without comments.
func workflowJobs(t *testing.T, name string) map[string]string {
	t.Helper()
	_, text, found := strings.Cut(readWorkflow(t, name), "\njobs:\n")
	if !found {
		t.Fatalf("%s has no jobs", name)
	}
	text = regexp.MustCompile(`(?m)(^|\s)#.*$`).ReplaceAllString(text, "")
	jobs := map[string]string{}
	keys := jobKey.FindAllStringSubmatchIndex(text, -1)
	for i, key := range keys {
		end := len(text)
		if i+1 < len(keys) {
			end = keys[i+1][0]
		}
		jobs[text[key[2]:key[3]]] = text[key[1]:end]
	}
	return jobs
}

func requireNone(t *testing.T, name, text string, bans ...string) {
	t.Helper()
	for _, ban := range bans {
		if strings.Contains(text, ban) {
			t.Errorf("%s: must not have %q", name, ban)
		}
	}
}

// Release-chain hardening: release-triggered workflows validate the tag from
// a default-branch checkout and never re-resolve a tag for a checkout.
func TestReleaseWorkflowsValidateTheirTags(t *testing.T) {
	names := []string{"android-release.yml", "android-firebase.yml", "android-play.yml", "ios-testflight.yml"}
	for _, name := range names {
		text := readWorkflow(t, name)
		requireAll(t, name, text, "scripts/check-release-tag.sh", "EXPECTED_SHA")
		if strings.Contains(text, "refs/tags/") {
			t.Errorf("%s must not check out a tag by name after checking it", name)
		}
	}
	release := readWorkflow(t, "release.yml")
	requireAll(t, "release.yml", release, "scripts/check-action-pins.sh")
}

func TestLaterReleaseJobsUseVerifiedCommit(t *testing.T) {
	requireAll(t, "android-release.yml", readWorkflow(t, "android-release.yml"),
		"outputs:\n      sha: ${{ steps.tag.outputs.sha }}", "id: tag", "sha: ${{ needs.preflight.outputs.sha }}")
	requireAll(t, "android.yml", readWorkflow(t, "android.yml"), "ref: ${{ inputs.sha || github.ref }}")
}

func TestSingleJobReleaseWorkflowsCheckTrustedTag(t *testing.T) {
	afterRelease := "ref: ${{ github.event_name == 'workflow_run' && github.event.workflow_run.head_sha || github.ref }}"
	refs := map[string]string{
		"android-firebase.yml": afterRelease,
		// Also builds a tag by hand, so it takes the commit the check returned.
		"android-play.yml":   "ref: ${{ steps.tag.outputs.sha || github.ref }}",
		"ios-testflight.yml": afterRelease,
	}
	for _, name := range []string{"android-firebase.yml", "android-play.yml", "ios-testflight.yml"} {
		text := readWorkflow(t, name)
		def := strings.Index(text, "ref: ${{ github.event.repository.default_branch }}")
		check := strings.Index(text, "scripts/check-release-tag.sh")
		sha := strings.Index(text, refs[name])
		if def < 0 || check < 0 || sha < 0 || def >= check || check >= sha {
			t.Errorf("%s must run the tag check from the default branch before checking out the release", name)
		}
	}
}

// A release stops before anything is built when the phone app's version isn't
// the tag's: the check runs here as the workflow has it.
func TestReleaseChecksThePhoneAppsVersion(t *testing.T) {
	const name = "The phone app's version is the tag's"
	text := readWorkflow(t, "release.yml")
	// The verify job, which every job that builds waits for: up to the next job.
	_, verify, _ := strings.Cut(text, "\n  verify:\n")
	verify = regexp.MustCompile(`(?m)^  [a-z-]+:$`).Split(verify, 2)[0]
	_, step, found := strings.Cut(verify, "- name: "+name+"\n        run: |\n")
	if !found || !strings.Contains(text, "\n    needs: verify\n") {
		t.Fatalf("release.yml: the verify job must have the step %q", name)
	}
	script, _, _ := strings.Cut(step, "\n\n")
	dir := t.TempDir()
	app := filepath.Join(dir, "client/apps/mobile/app.json")
	if err := os.MkdirAll(filepath.Dir(app), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app, []byte(`{"expo":{"version":"0.3.4"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for tag, want := range map[string]bool{"v0.3.4": true, "v0.3.4-rc.1": true, "v0.3.5": false, "v0.3.40": false} {
		cmd := exec.Command("bash", "-e", "-c", script)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "GITHUB_REF_NAME="+tag)
		if out, err := cmd.CombinedOutput(); (err == nil) != want {
			t.Errorf("tag %s with app version 0.3.4: passed %v, want %v: %s", tag, err == nil, want, out)
		}
	}
}
