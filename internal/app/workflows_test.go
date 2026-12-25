// These tests check the release workflows' trust boundaries and publication order.
package app

import (
	"os"
	"os/exec"
	"path/filepath"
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

func TestReleaseSignsBothImagesBeforePublishing(t *testing.T) {
	const name = "release.yml"
	text := readWorkflow(t, name)
	build, rest, _ := strings.Cut(text, "\n  sign:\n")
	sign, publish, _ := strings.Cut(rest, "\n  goreleaser:\n")
	requireAll(t, name, build, "images:\n    needs: verify",
		"server: ${{ env.SERVER_IMAGE }}@${{ steps.server.outputs.digest }}",
		"web: ${{ env.WEB_IMAGE }}@${{ steps.web.outputs.digest }}")
	if strings.Count(build, "push-by-digest=true") != 2 || strings.Contains(build, ":latest") {
		t.Error("the builds must push only by digest")
	}
	requireAll(t, name, sign, "needs: images", "id-token: write", "packages: write",
		"SERVER: ${{ needs.images.outputs.server }}", "WEB: ${{ needs.images.outputs.web }}")
	if strings.Count(text, "id-token: write") != 1 || strings.Contains(sign, "continue-on-error") {
		t.Error("only the signing job may request OIDC and it must fail on error")
	}
	requireAll(t, name, sign, `cosign sign --yes "$SERVER" "$WEB"`)
	if strings.Contains(sign, "actions/checkout@") || strings.Contains(sign, "imagetools") {
		t.Error("the signing job must only sign")
	}
	publish, tags, _ := strings.Cut(publish, "\n  tag-images:\n")
	requireAll(t, name, publish, "needs: sign", "goreleaser/goreleaser-action@", "--latest")
	if strings.Contains(publish, "imagetools") {
		t.Error("the images get their tags after the release is out, in a job that can run again")
	}
	requireAll(t, name, tags, "needs: [images, goreleaser]", `for image in "$SERVER" "$WEB"`,
		"LATEST: ${{ steps.line.outputs.latest }}", `if [ "$LATEST" = true ]`, ":latest", "imagetools create --prefer-index=false")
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

// Which releases are out decides what a tag may move: a patch for an older
// line must take nobody back.
func TestReleaseLine(t *testing.T) {
	for _, c := range []struct{ tag, out, want string }{
		{"v0.3.4", "v0.3.3 v0.3.2", "branch=release/v0.3 newest=true latest=true"},
		{"v0.3.10", "v0.3.9 v0.3.2", "branch=release/v0.3 newest=true latest=true"},
		{"v0.4.0-rc.1", "v0.3.5", "branch=release/v0.4 newest=true latest=false"},
		{"v0.3.5", "v0.4.0-rc.1 v0.3.4", "branch=release/v0.3 newest=false latest=true"}, // testers are on the candidate
		{"v0.4.0", "v0.3.5 v0.4.0-rc.1", "branch=release/v0.4 newest=true latest=true"},
		{"v0.4.0", "v0.4.0 v0.3.5", "branch=release/v0.4 newest=true latest=true"}, // run again
		{"v0.4.0-rc.2", "v0.4.0 v0.3.5", "branch=release/v0.4 newest=false latest=false"},
		{"v0.3.6", "v0.4.0 v0.3.5", "branch=release/v0.3 newest=false latest=false"},
		{"v0.1.0", "", "branch=release/v0.1 newest=true latest=true"},
	} {
		got, err := runScript(t, c.out, "TAG="+c.tag, "release-line.sh")
		if err != nil || strings.Join(strings.Fields(got), " ") != c.want {
			t.Errorf("%s with %q out: %q, %v; want %q", c.tag, c.out, got, err, c.want)
		}
	}
	for _, tag := range []string{"v0.3", "v0.3.4; true", "main"} {
		if got, err := runScript(t, "", "TAG="+tag, "release-line.sh"); err == nil {
			t.Errorf("%q passed: %q", tag, got)
		}
	}
}

// GoReleaser picks a tag of the commit by itself, and takes v0.4.0-rc.2 for
// v0.4.0 when both are on it.
func TestReleaseNamesItsTag(t *testing.T) {
	requireAll(t, "release.yml", readWorkflow(t, "release.yml"), "GORELEASER_CURRENT_TAG: ${{ github.ref_name }}")
}

func TestUpdateTagRuntime(t *testing.T) {
	for _, c := range []struct{ ref, version, runtime, want string }{
		{"v0.3.5", "0.3.5", `"0.3.3"`, "0.3.3"},
		{"v0.4.0-rc.1", "0.4.0", `"0.4.0"`, "0.4.0"},
		{"v0.3.3", "0.3.3", `{"policy": "appVersion"}`, "0.3.3"}, // a tag from before
		{"v0.3.5", "0.3.4", `"0.3.3"`, ""},                       // the version was not raised
		{"v0.4.0", "0.4.0", `"0.3.3"`, ""},                       // a new minor on the old native side
		{"v0.3.5", "0.3.5", `"0.3.6"`, ""},
		{"v0.3.5", "0.3.5", `"0.3"`, ""},
		{"v0.3.5", "0.3.5", `{"policy": "fingerprint"}`, ""},
	} {
		dir := t.TempDir()
		file := filepath.Join(dir, "client/apps/mobile/app.json")
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		app := `{"expo": {"version": "` + c.version + `", "runtimeVersion": ` + c.runtime + `}}`
		if err := os.WriteFile(file, []byte(app), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := runScript(t, "", "REF="+c.ref, "check-update-tag.sh", "runtime", dir)
		if strings.TrimSpace(got) != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%+v: %q, %v", c, got, err)
		}
	}
}

// An update goes to phones only from a stable release.
func TestUpdateTagName(t *testing.T) {
	for ref, want := range map[string]bool{"v0.3.5": true, "v0.4.0-rc.1": false, "v0.3.3-ota.1": false, "main": false, "v0.3": false} {
		if _, err := runScript(t, "", "REF="+ref, "check-update-tag.sh", "name"); (err == nil) != want {
			t.Errorf("%s: %v, want %t", ref, err, want)
		}
	}
}

// runScript runs a script of scripts/ with one variable and a gh that answers
// with the releases in out, and returns what it prints.
func runScript(t *testing.T, out, env, name string, args ...string) (string, error) {
	t.Helper()
	bin := t.TempDir()
	gh := "#!/bin/sh\nprintf '%s\\n' " + out + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil { //nolint:gosec // a program for this test
		t.Fatal(err)
	}
	cmd := exec.Command("sh", append([]string{filepath.Join("../../scripts", name)}, args...)...) //nolint:gosec // scripts of this repository
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GITHUB_REPOSITORY=o/r", env)
	body, err := cmd.Output()
	return string(body), err
}
