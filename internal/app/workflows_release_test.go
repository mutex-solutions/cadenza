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
	"slices"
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
	for name, job := range map[string]string{"ios-testflight.yml": "upload", "android-play.yml": "upload", "phone-release.yml": "submit"} {
		upload := workflowJobs(t, name)[job]
		if strings.Count(upload, `BUNDLE_FROZEN: "true"`) != strings.Count(upload, "run: bundle ") || !strings.Contains(upload, "run: bundle install") {
			t.Errorf("%s: every bundle command must take exactly Gemfile.lock", name)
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
	for name, signers := range signingJobs {
		for _, job := range signers {
			if !regexp.MustCompile(`(?m)^ {10}cosign-release: v\d+\.\d+\.\d+\s*$`).MatchString(workflowJobs(t, name)[job]) {
				t.Errorf("%s: %s must pin one exact Cosign version", name, job)
			}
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
	requireAll(t, "ci.yml archives", workflowJobs(t, "ci.yml")["archives"], "version: "+pinned[1])
}

// What is packed is what gets checked for its licences: every archive and both
// images in CI, and the release's own archives before they are signed.
func TestPackagedLicencesAreChecked(t *testing.T) {
	const archives = "cadenza-check contents dist/*.tar.gz dist/*.zip"
	ci := workflowJobs(t, "ci.yml")
	requireAll(t, "ci.yml archives", ci["archives"], archives)
	requireAll(t, "ci.yml docker", ci["docker"], "docker export", "cadenza-check contents")
	requireAll(t, "ci.yml web-image", ci["web-image"], "docker export", "cadenza-check contents")
	requireAll(t, "ci.yml lint-repo", ci["lint-repo"], "cadenza-check notices")
	requireAll(t, "android.yml apk", workflowJobs(t, "android.yml")["apk"],
		"--init-script ../licences/android-parts.gradle", " :app:licenceParts ", "git diff --exit-code -- client/apps/mobile/licences/android.txt")
	requireAll(t, "ios.yml simulator", workflowJobs(t, "ios.yml")["simulator"], "node licences/pods.mjs ios/Podfile.lock")
	builder := workflowJobs(t, "release.yml")["goreleaser"]
	pack, check, upload := strings.Index(builder, "goreleaser-action@"), strings.Index(builder, archives), strings.Index(builder, "name: checksums")
	if pack < 0 || check < pack || upload < check {
		t.Error("release.yml must check the archives after they are packed and before their checksums are signed")
	}
}

// The check of the phone app's native side installs packages with pnpm: on a
// release branch that has to be there first, also when only text changed.
func TestNativeSideIsCheckedOnReleaseBranches(t *testing.T) {
	const onRelease = "startsWith(github.base_ref || github.ref_name, 'release/v')"
	job := workflowJobs(t, "ci.yml")["lint-repo"]
	check := strings.Index(job, "cadenza-check patch")
	for _, tool := range []string{"uses: pnpm/action-setup@", "uses: actions/setup-node@"} {
		at := strings.Index(job, tool)
		if at < 0 || check < at {
			t.Fatalf("%s must come before cadenza-check patch", tool)
		}
		step := job[strings.LastIndex(job[:at], "\n      - "):at]
		requireAll(t, tool, step, onRelease)
	}
}

func TestReleaseBuildsTheWebAppWithoutKeys(t *testing.T) {
	jobs := workflowJobs(t, "release.yml")
	requireAll(t, "release.yml web", jobs["web"], "needs: verify", "make web", "name: webapp")
	requireNone(t, "release.yml web", jobs["web"], "secrets.", "environment:", "permissions:", "cache:")
	builder := jobs["goreleaser"]
	requireAll(t, "release.yml goreleaser", builder, "needs: [sign, web]", "environment: release", "name: webapp", "cache: false")
	requireNone(t, "release.yml goreleaser", builder, append([]string{"setup-node", "packages: write"}, runsPackages...)...)
	// The images need the update check's key. Their Dockerfiles run packages in
	// the stage web alone, and a build context of that name replaces it.
	images := jobs["images"]
	requireAll(t, "release.yml images", images, "environment: release", "name: webapp",
		"path: ${{ runner.temp }}/web/src/client/apps/web/dist")
	requireNone(t, "release.yml images", images, append([]string{"setup-node"}, runsPackages...)...)
	builds := strings.Count(images, "docker/build-push-action@")
	if builds != 2 || strings.Count(images, "build-contexts: web=${{ runner.temp }}/web\n") != builds {
		t.Error("release.yml images: every build must take the web app of the job web, or it runs npm packages next to a key")
	}
	for _, name := range []string{"Dockerfile", "web.Dockerfile"} {
		body, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, _ := strings.Cut(string(body), " AS web\n")
		_, rest, found := strings.Cut(rest, "\nFROM ")
		if !found {
			t.Fatalf("%s has no stage web before the others", name)
		}
		requireAll(t, name, rest, "COPY --from=web /src/client/apps/web/dist/ ")
		requireNone(t, name, rest, append([]string{"FROM --platform=$BUILDPLATFORM node", "corepack"}, runsPackages...)...)
	}
}

// signingJobs are the jobs that may ask for a signing identity. A release signs
// its images before anything is built from the tag, and its checksums once the
// archives are there.
var signingJobs = map[string][]string{"release.yml": {"sign", "sign-checksums"}, "android-release.yml": {"sign"}}

func TestOnlyTheSigningJobsCanSign(t *testing.T) {
	for name, signers := range signingJobs {
		jobs := workflowJobs(t, name)
		for job, text := range jobs {
			if strings.Contains(text, "id-token: write") != slices.Contains(signers, job) {
				t.Errorf("%s: only %v may ask for a signing identity; look at %s", name, signers, job)
			}
		}
		if strings.Count(readWorkflow(t, name), "id-token: write") != len(signers) {
			t.Errorf("%s: id-token must be granted to the signing jobs, not to the workflow", name)
		}
		last := jobs[signers[len(signers)-1]]
		requireAll(t, name, last, "cosign sign-blob --yes --bundle", "cosign verify-blob")
		for _, job := range signers {
			requireNone(t, name+" "+job, jobs[job], "actions/checkout", "contents: write", "continue-on-error", "imagetools")
		}
	}
}

func TestReleaseSignsBeforeItPublishes(t *testing.T) {
	jobs := workflowJobs(t, "release.yml")
	images, sign := jobs["images"], jobs["sign"]
	requireAll(t, "images", images, "needs: [verify, web]",
		"server: ${{ env.SERVER_IMAGE }}@${{ steps.server.outputs.digest }}",
		"web: ${{ env.WEB_IMAGE }}@${{ steps.web.outputs.digest }}")
	if strings.Count(images, "push-by-digest=true") != 2 {
		t.Error("the builds must push only by digest")
	}
	requireNone(t, "images", images, ":latest", "tags:")
	requireAll(t, "sign", sign, "needs: images", "packages: write",
		"SERVER: ${{ needs.images.outputs.server }}", "WEB: ${{ needs.images.outputs.web }}")
	last := -1
	for _, step := range []string{`cosign sign --yes "$SERVER" "$WEB"`, `cosign verify "${signer[@]}" "$SERVER"`,
		`cosign verify "${signer[@]}" "$WEB"`} {
		at := strings.Index(sign, step)
		if at <= last {
			t.Errorf("sign: %q is missing or comes too early", step)
		}
		last = at
	}
	// Each job waits for the one before: archives after signed images, their
	// signature, the public release, and only then the tags Hosted deploys by.
	requireAll(t, "goreleaser", jobs["goreleaser"], "needs: [sign, web]")
	requireAll(t, "sign-checksums", jobs["sign-checksums"], "needs: goreleaser")
	requireAll(t, "publish", jobs["publish"], "needs: sign-checksums", "scripts/publish-release.sh",
		`"$GITHUB_REF_NAME" signed "$LATEST"`, "LATEST: ${{ steps.line.outputs.latest }}")
	requireAll(t, "homebrew", jobs["homebrew"], "needs: publish", "environment: release",
		"if: needs.publish.outputs.latest == 'true'")
	requireAll(t, "tag-images", jobs["tag-images"], "needs: [images, publish]", "imagetools create --prefer-index=false")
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

// A signing job checks its own signature with the issuer and identity that
// SECURITY.md tells people to check with, so the two can't drift apart.
func TestSignaturesAreCheckedAsSecurityMdSays(t *testing.T) {
	const issuer = "--certificate-oidc-issuer https://token.actions.githubusercontent.com"
	const signer = "https://github.com/mutex-solutions/cadenza/.github/workflows/"
	guide, err := os.ReadFile("../../SECURITY.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ workflow, job, inJob, inGuide string }{
		{"release.yml", "sign", `"` + signer + `release.yml@refs/tags/$GITHUB_REF_NAME"`, `"` + signer + `release.yml@refs/tags/$tag"`},
		{"release.yml", "sign-checksums", `"` + signer + `release.yml@refs/tags/$GITHUB_REF_NAME"`, `"` + signer + `release.yml@refs/tags/$tag"`},
		{"android-release.yml", "sign", signer + "android-release.yml@refs/heads/main ", signer + "android-release.yml@refs/heads/main "},
	} {
		job := workflowJobs(t, c.workflow)[c.job]
		requireAll(t, c.workflow+" "+c.job, job, issuer, "--certificate-identity "+c.inJob)
		requireNone(t, c.workflow+" "+c.job, job, "--certificate-identity-regexp", "--certificate-oidc-issuer-regexp")
		requireAll(t, "SECURITY.md", string(guide), issuer, "--certificate-identity "+c.inGuide)
	}
}

// A job that hangs would hold the release, and the phone builds that wait for
// it, for GitHub's six hours.
func TestEveryReleaseJobHasATimeLimit(t *testing.T) {
	for job, text := range workflowJobs(t, "release.yml") {
		requireAll(t, "release.yml "+job, text, "\n    timeout-minutes: ")
	}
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
func publishDraft(t *testing.T, tag string, change func(draft, signed string), latest ...string) (string, error) {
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
	cmd := exec.Command("sh", append([]string{"../../scripts/publish-release.sh", tag, signed}, latest...)...) //nolint:gosec // a script of this repository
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
	// The tag and whether release-line.sh calls it latest: a patch for an older line is not.
	publishes := map[[2]string]string{
		{"v1.2.3", "true"}:       "--draft=false --prerelease=false --latest --repo",
		{"v1.2.3", "false"}:      "--draft=false --latest=false --repo",
		{"v1.2.3-rc.1", "false"}: "--draft=false --latest=false --repo",
	}
	for release, flags := range publishes {
		tag := release[0]
		calls, err := publishDraft(t, tag, nil, release[1])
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
	// android-release.yml adds the APK and its own signature once the release is public.
	if calls, err := publishDraft(t, "v1.2.3", func(draft, _ string) {
		write(t, filepath.Join(draft, ".public"), "", 0o600)
		write(t, filepath.Join(draft, "checksums.txt.sigstore.json"), "signature", 0o600)
		write(t, filepath.Join(draft, "cadenza-android-arm64.apk"), "apk", 0o600)
		write(t, filepath.Join(draft, "cadenza-android-arm64.apk.sigstore.json"), "its signature", 0o600)
	}); err != nil || calls != "" {
		t.Errorf("an attempt after the APK was attached to the published release must end well and change nothing; got %v and %q", err, calls)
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
