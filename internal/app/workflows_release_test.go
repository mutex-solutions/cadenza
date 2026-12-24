// These tests check which release job may hold which key, and that nothing is
// published before it is signed.
package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// runsPackages are the commands that run code of npm packages.
var runsPackages = []string{"pnpm install", "pnpm --filter", "npx ", "expo export", "make web", "npm ci", "npm install"}

var secretUse = regexp.MustCompile(`secrets\.([A-Z0-9_]+)`)

func TestSecretsAreReadOnlyInEnvironments(t *testing.T) {
	files, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows: %v", err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		for job, text := range workflowJobs(t, name) {
			for _, use := range secretUse.FindAllStringSubmatch(text, -1) {
				if use[1] != "GITHUB_TOKEN" && !strings.Contains(text, "\n    environment:") {
					t.Errorf("%s: job %s reads %s without an environment, so any branch could", name, job, use[1])
				}
			}
		}
	}
}

func TestUpdateIsExportedWithoutKeys(t *testing.T) {
	jobs := workflowJobs(t, "ota.yml")
	requireAll(t, "ota.yml export", jobs["export"], "pnpm install --frozen-lockfile", "expo export", "inputs.rollback == ''")
	requireNone(t, "ota.yml export", jobs["export"], "secrets.", "environment:", "cache: pnpm")
	requireAll(t, "ota.yml ota", jobs["ota"], "needs: export", "environment: updates", "github.ref == 'refs/heads/main'",
		"needs.export.result == 'skipped' && inputs.rollback != ''", "runtime=$(sh scripts/check-update-tag.sh runtime release)")
	requireNone(t, "ota.yml ota", jobs["ota"], append([]string{"setup-node", "working-directory: release"}, runsPackages...)...)
}

func TestReleaseToolsAreLocked(t *testing.T) {
	for _, name := range []string{"ios-testflight.yml", "android-play.yml"} {
		for job, text := range workflowJobs(t, name) {
			if strings.Contains(text, "bundle install") {
				requireAll(t, name+" "+job, text, `BUNDLE_FROZEN: "true"`)
			}
		}
	}
	lock, err := os.ReadFile("../../client/apps/mobile/Gemfile.lock")
	if err != nil {
		t.Fatal(err)
	}
	gemfile, err := os.ReadFile("../../client/apps/mobile/Gemfile")
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`gem "fastlane", "([0-9.]+)"`).FindSubmatch(gemfile)
	if version == nil {
		t.Fatal("the Gemfile must name one exact fastlane version")
	}
	requireAll(t, "Gemfile.lock", string(lock), "\n  arm64-darwin\n", "\n  x86_64-linux\n",
		"\n    fastlane ("+string(version[1])+")\n")
	for _, name := range []string{"release.yml", "android-release.yml"} {
		if !regexp.MustCompile(`(?m)^ {10}cosign-release: v\d+\.\d+\.\d+\s*$`).MatchString(workflowJobs(t, name)["sign"]) {
			t.Errorf("%s must pin one exact Cosign version", name)
		}
	}
	builder := workflowJobs(t, "release.yml")["goreleaser"]
	pinned := regexp.MustCompile(`(?m)^ {10}version: (v\d+\.\d+\.\d+)\s*$`).FindStringSubmatch(builder)
	if pinned == nil {
		t.Fatal("release.yml must pin one exact GoReleaser version")
	}
	notes, err := os.ReadFile("../../RELEASING.md")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, "RELEASING.md", string(notes), "goreleaser/v2@"+pinned[1])
}

func TestReleaseBuildsTheWebAppWithoutKeys(t *testing.T) {
	jobs := workflowJobs(t, "release.yml")
	requireAll(t, "release.yml web", jobs["web"], "needs: verify", "make web", "name: webapp")
	requireNone(t, "release.yml web", jobs["web"], "secrets.", "environment:", "permissions:", "cache:")
	builder := jobs["goreleaser"]
	requireAll(t, "release.yml goreleaser", builder, "needs: web", "environment: release", "name: webapp", "cache: false")
	requireNone(t, "release.yml goreleaser", builder, append([]string{"setup-node", "packages: write"}, runsPackages...)...)
}

func TestOnlyTheSigningJobsCanSign(t *testing.T) {
	release, android := workflowJobs(t, "release.yml"), workflowJobs(t, "android-release.yml")
	for name, jobs := range map[string]map[string]string{"release.yml": release, "android-release.yml": android} {
		for job, text := range jobs {
			if strings.Contains(text, "id-token: write") != (job == "sign") {
				t.Errorf("%s: the job sign, and no other, may ask for a signing identity; look at %s", name, job)
			}
		}
		if strings.Count(readWorkflow(t, name), "id-token: write") != 1 {
			t.Errorf("%s: id-token must be granted to one job, not to the workflow", name)
		}
		requireAll(t, name, jobs["sign"], "cosign sign-blob --yes --bundle", "cosign verify-blob")
		requireNone(t, name+" sign", jobs["sign"], "actions/checkout", "contents: write", "continue-on-error")
	}
}

func TestReleaseSignsBeforeItPublishes(t *testing.T) {
	jobs := workflowJobs(t, "release.yml")
	images, sign := jobs["images"], jobs["sign"]
	requireAll(t, "images", images, "needs: verify",
		"server: ${{ env.SERVER_IMAGE }}@${{ steps.server.outputs.digest }}",
		"web: ${{ env.WEB_IMAGE }}@${{ steps.web.outputs.digest }}")
	if strings.Count(images, "push-by-digest=true") != 2 {
		t.Error("the builds must push only by digest")
	}
	requireNone(t, "images", images, ":latest", "tags:", "environment:")
	requireAll(t, "sign", sign, "needs: [images, goreleaser]", "packages: write",
		"SERVER: ${{ needs.images.outputs.server }}", "WEB: ${{ needs.images.outputs.web }}")
	last := -1
	for _, step := range []string{`cosign sign --yes "$SERVER" "$WEB"`, `cosign verify "${signer[@]}" "$SERVER"`,
		`cosign verify "${signer[@]}" "$WEB"`, "cosign verify-blob", "imagetools create --prefer-index=false"} {
		at := strings.Index(sign, step)
		if at <= last {
			t.Errorf("sign: %q is missing or comes too early", step)
		}
		last = at
	}
	requireAll(t, "publish", jobs["publish"], "needs: sign", "scripts/publish-release.sh")
	requireAll(t, "homebrew", jobs["homebrew"], "needs: publish", "environment: release")
	for job, text := range jobs {
		if job != "publish" {
			requireNone(t, job, text, "gh release edit", "publish-release.sh")
		}
	}
	config, err := os.ReadFile("../../.goreleaser.yml")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, ".goreleaser.yml", string(config), "\n  draft: true\n", "\n  replace_existing_draft: true\n")
}

func TestAPKLeavesTheSignedChecksumsAlone(t *testing.T) {
	attach := workflowJobs(t, "android-release.yml")["release"]
	requireAll(t, "android-release.yml", attach, "needs: sign", "cadenza-android-arm64.apk.sigstore.json")
	requireNone(t, "android-release.yml", attach, "checksums.txt")
}

// fakeGitHub is a gh whose release is the folder $DRAFT, public if that has a
// file .public; it logs changes, and of an upload the file's name and content.
const fakeGitHub = `#!/bin/sh
case "$1 $2" in
"release download") cp "$DRAFT"/* "$5" ;;
"release upload") echo "upload $3 ${4##*/}: $(cat "$4")" >> "$GH_LOG" ;;
"api "*)
	[ -e "$DRAFT/.public" ] && echo 42 && exit
	[ -e "$DRAFT/.error" ] && echo "gh: Server Error (HTTP 502)" >&2 && exit 1
	echo "gh: Not Found (HTTP 404)" >&2
	exit 1
	;;
*) echo "$*" >> "$GH_LOG" ;;
esac
`

func write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// publishDraft runs publish-release.sh on a draft that change may alter, and
// returns what it changed on GitHub.
func publishDraft(t *testing.T, tag string, change func(draft, signed string)) (string, error) {
	t.Helper()
	bin, draft, signed := t.TempDir(), t.TempDir(), t.TempDir()
	log := filepath.Join(bin, "log")
	write(t, filepath.Join(bin, "gh"), fakeGitHub, 0o700)
	write(t, filepath.Join(draft, "cadenza_linux_amd64.tar.gz"), "archive", 0o600)
	sums := fmt.Sprintf("%x  cadenza_linux_amd64.tar.gz\n", sha256.Sum256([]byte("archive")))
	write(t, filepath.Join(draft, "checksums.txt"), sums, 0o600)
	write(t, filepath.Join(signed, "checksums.txt"), sums, 0o600)
	write(t, filepath.Join(signed, "checksums.txt.sigstore.json"), "signature", 0o600)
	if change != nil {
		change(draft, signed)
	}
	cmd := exec.Command("sh", "../../scripts/publish-release.sh", tag, signed)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"DRAFT="+draft, "GH_LOG="+log, "GITHUB_REPOSITORY=o/r")
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	calls, readErr := os.ReadFile(log)
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	return string(calls), err
}

func TestPublishRelease(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the release runs on Linux")
	}
	publishes := map[string]string{
		"v1.2.3":      "--draft=false --prerelease=false --latest --repo",
		"v1.2.3-rc.1": "--draft=false --latest=false --repo",
	}
	for tag, flags := range publishes {
		calls, err := publishDraft(t, tag, nil)
		want := "upload " + tag + " checksums.txt.sigstore.json: signature\nrelease edit " + tag + " " + flags + " o/r\n"
		if err != nil || calls != want {
			t.Errorf("%s: want the calls\n%sgot %v and\n%s", tag, want, err, calls)
		}
	}
	if _, err := publishDraft(t, "v1.2.3", func(draft, _ string) {
		write(t, filepath.Join(draft, "checksums.txt.sigstore.json"), "earlier", 0o600)
	}); err != nil {
		t.Errorf("a second attempt must work: %v", err)
	}
	if calls, err := publishDraft(t, "v1.2.3", func(draft, _ string) {
		write(t, filepath.Join(draft, ".public"), "", 0o600)
		write(t, filepath.Join(draft, "checksums.txt.sigstore.json"), "signature", 0o600)
	}); err != nil || calls != "" {
		t.Errorf("an attempt after this release was published must end well and change nothing; got %v and %q", err, calls)
	}
	refuses := map[string]func(draft, signed string){
		"a changed archive": func(draft, _ string) {
			write(t, filepath.Join(draft, "cadenza_linux_amd64.tar.gz"), "other", 0o600)
		},
		"an archive nobody signed": func(draft, _ string) { write(t, filepath.Join(draft, "extra.tar.gz"), "x", 0o600) },
		"other checksums": func(draft, _ string) {
			sum := sha256.Sum256([]byte("other"))
			write(t, filepath.Join(draft, "cadenza_linux_amd64.tar.gz"), "other", 0o600)
			write(t, filepath.Join(draft, "checksums.txt"), fmt.Sprintf("%x  cadenza_linux_amd64.tar.gz\n", sum), 0o600)
		},
		"a missing archive": func(draft, _ string) {
			if err := os.Remove(filepath.Join(draft, "cadenza_linux_amd64.tar.gz")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(draft, "checksums.txt.sigstore.json"), "earlier", 0o600)
		},
		"a public release without this signature": func(draft, _ string) {
			write(t, filepath.Join(draft, ".public"), "", 0o600)
		},
		"an unknown state": func(draft, _ string) { write(t, filepath.Join(draft, ".error"), "", 0o600) },
		"no signature": func(_, signed string) {
			write(t, filepath.Join(signed, "checksums.txt.sigstore.json"), "", 0o600)
		},
	}
	for name, change := range refuses {
		if calls, err := publishDraft(t, "v1.2.3", change); err == nil || calls != "" {
			t.Errorf("%s: must be refused with nothing changed on GitHub; got %v and %q", name, err, calls)
		}
	}
}
