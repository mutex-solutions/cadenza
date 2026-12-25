// These tests run steps of the release workflows with stand-ins for gh and docker.
package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// runStep runs the script of one step the way GitHub does, with fakes for the
// commands it calls. It returns what they wrote to $CALLS and the step's error.
func runStep(t *testing.T, workflow, job, step string, fakes map[string]string, env ...string) (string, error) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the release runs on Linux")
	}
	_, text, found := strings.Cut(workflowJobs(t, workflow)[job], "- name: "+step+"\n")
	_, text, run := strings.Cut(text, "run: |\n")
	if !found || !run {
		t.Fatalf("%s: %s has no step %q with a script", workflow, job, step)
	}
	script := regexp.MustCompile(`^(?: {10}.*\n|\s*\n)+`).FindString(text)
	options := "set -e\n"
	if strings.Contains(readWorkflow(t, workflow), "\n    shell: bash\n") {
		options = "set -eo pipefail\n" // what GitHub runs for "shell: bash"
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	for name, body := range fakes {
		write(t, filepath.Join(bin, name), "#!/bin/sh\n"+body, 0o700)
	}
	file := filepath.Join(bin, "step.sh")
	write(t, file, options+script, 0o600)
	cmd := exec.Command("bash", "--noprofile", "--norc", file)
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GITHUB_REPOSITORY=o/r", "CALLS="+log)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	calls, readErr := os.ReadFile(log)
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	return string(calls), err
}

// The fake gh prints more than a pipe holds, so a reader that stops after the
// first line always breaks the pipe.
func TestReleaseAcceptsACommitWithManySuccessfulRuns(t *testing.T) {
	const gh = `exec awk 'BEGIN { for (i = 0; i < 20000; i++) print "https://github.com/o/r/actions/runs/" i }'`
	for _, step := range []string{"CI passed on the tagged commit", "macOS and iOS passed on the tagged commit"} {
		if _, err := runStep(t, "release.yml", "verify", step, map[string]string{"gh": gh}, "GITHUB_SHA=abc"); err != nil {
			t.Errorf("%s: a commit with many successful runs is refused: %v", step, err)
		}
		if _, err := runStep(t, "release.yml", "verify", step, map[string]string{"gh": ""}, "GITHUB_SHA=abc"); err == nil {
			t.Errorf("%s: a commit without a successful run is accepted", step)
		}
	}
}

// GoReleaser would add its files to a release that is already public, before anything is signed.
func TestNothingIsBuiltIntoAPublicRelease(t *testing.T) {
	const step = "The tag has no public release yet"
	for answer, goesOn := range map[string]bool{
		"echo 'gh: Not Found (HTTP 404)' >&2; exit 1": true,
		"echo 42": false,
		"echo 'gh: Server Error (HTTP 502)' >&2; exit 1": false,
	} {
		_, err := runStep(t, "release.yml", "goreleaser", step, map[string]string{"gh": answer}, "GITHUB_REF_NAME=v1.2.3")
		if (err == nil) != goesOn {
			t.Errorf("gh says %q: want the release to go on %v, got %v", answer, goesOn, err)
		}
	}
	builder := workflowJobs(t, "release.yml")["goreleaser"]
	if strings.Index(builder, step) > strings.Index(builder, "goreleaser/goreleaser-action@") {
		t.Error("the check must come before GoReleaser")
	}
}

func TestOnlyStableImagesBecomeLatest(t *testing.T) {
	const create = "buildx imagetools create --prefer-index=false "
	// The tag and whether release-line.sh calls it latest.
	for release, want := range map[[2]string]string{
		{"v1.2.3", "true"}: create + "--tag r/server:v1.2.3 --tag r/server:latest r/server@sha256:aa\n" +
			create + "--tag r/web:v1.2.3 --tag r/web:latest r/web@sha256:bb\n",
		{"v1.2.3", "false"}: create + "--tag r/server:v1.2.3 r/server@sha256:aa\n" +
			create + "--tag r/web:v1.2.3 r/web@sha256:bb\n",
		{"v1.2.3-rc.1", "false"}: create + "--tag r/server:v1.2.3-rc.1 r/server@sha256:aa\n" +
			create + "--tag r/web:v1.2.3-rc.1 r/web@sha256:bb\n",
	} {
		calls, err := runStep(t, "release.yml", "tag-images", "Tag the signed images", map[string]string{"docker": `echo "$*" >> "$CALLS"`},
			"GITHUB_REF_NAME="+release[0], "LATEST="+release[1], "SERVER=r/server@sha256:aa", "WEB=r/web@sha256:bb")
		if err != nil || calls != want {
			t.Errorf("%v: want the calls\n%sgot %v and\n%s", release, want, err, calls)
		}
	}
}

func TestHomebrewTakesTheSignedChecksums(t *testing.T) {
	tap := workflowJobs(t, "release.yml")["homebrew"]
	requireAll(t, "homebrew", tap, "name: signed-checksums\n          path: signed\n",
		`gen-formula.sh "$ver" signed/checksums.txt cadenza > /tmp/cadenza.rb`,
		`gen-formula.sh "$ver" signed/checksums.txt cadenza-server > /tmp/cadenza-server.rb`)
	if strings.Count(tap, "gen-formula.sh") != 2 {
		t.Error("homebrew: every formula must come from the signed checksums")
	}
}

// A release that failed leaves a draft. An APK in it is a file checksums.txt
// does not name, so the release could not be published any more.
func TestAPKIsNotAttachedToADraft(t *testing.T) {
	// gh finds drafts too when the token may write.
	const gh = `case "$2" in view) echo "$IS_DRAFT" ;; *) echo "$*" >> "$CALLS" ;; esac`
	for isDraft, attaches := range map[string]bool{"false": true, "true": false} {
		calls, err := runStep(t, "android-release.yml", "release", "Attach to the release",
			map[string]string{"gh": gh, "sleep": ""}, "TAG=v1.2.3", "IS_DRAFT="+isDraft)
		if (err == nil) != attaches || strings.Contains(calls, "release upload v1.2.3 ") != attaches {
			t.Errorf("draft %s: want attached %v, got %v and %q", isDraft, attaches, err, calls)
		}
	}
}
