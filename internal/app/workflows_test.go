// These tests check the release workflows' trust boundaries and publication order.
package app

import (
	"os"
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
	_, tags, _ := strings.Cut(sign, `cosign sign --yes "$SERVER" "$WEB"`)
	requireAll(t, name, tags, `for image in "$SERVER" "$WEB"`, `^v[0-9]+\.[0-9]+\.[0-9]+$`,
		":latest", "imagetools create --prefer-index=false")
	requireAll(t, name, publish, "needs: sign", "goreleaser/goreleaser-action@", "--latest")
}

func TestLaterReleaseJobsUseVerifiedCommit(t *testing.T) {
	requireAll(t, "android-release.yml", readWorkflow(t, "android-release.yml"),
		"outputs:\n      sha: ${{ steps.tag.outputs.sha }}", "id: tag", "sha: ${{ needs.preflight.outputs.sha }}")
	requireAll(t, "android.yml", readWorkflow(t, "android.yml"), "ref: ${{ inputs.sha || github.ref }}")
}

func TestSingleJobReleaseWorkflowsCheckTrustedTag(t *testing.T) {
	for _, name := range []string{"android-firebase.yml", "android-play.yml", "ios-testflight.yml"} {
		text := readWorkflow(t, name)
		def := strings.Index(text, "ref: ${{ github.event.repository.default_branch }}")
		check := strings.Index(text, "scripts/check-release-tag.sh")
		sha := strings.Index(text, "ref: ${{ github.event_name == 'workflow_run' && github.event.workflow_run.head_sha || github.ref }}")
		if def < 0 || check < 0 || sha < 0 || def >= check || check >= sha {
			t.Errorf("%s must run the tag check from the default branch before checking out head_sha", name)
		}
	}
}
