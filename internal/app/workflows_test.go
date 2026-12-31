// These tests check the release workflows' trust boundaries and publication order.
package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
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

func TestReleaseSignsBothImagesBeforePublishing(t *testing.T) {
	const name = "release.yml"
	text := readWorkflow(t, name)
	build, rest, _ := strings.Cut(text, "\n  sign:\n")
	sign, publish, _ := strings.Cut(rest, "\n  goreleaser:\n")
	requireAll(t, name, build, "images:\n    needs: [verify, web]",
		"server: ${{ env.SERVER_IMAGE }}@${{ steps.server.outputs.digest }}",
		"web: ${{ env.WEB_IMAGE }}@${{ steps.web.outputs.digest }}")
	if strings.Count(build, "push-by-digest=true") != 2 || strings.Contains(build, ":latest") {
		t.Error("the builds must push only by digest")
	}
	requireAll(t, name, sign, "needs: images", "id-token: write", "packages: write",
		"SERVER: ${{ needs.images.outputs.server }}", "WEB: ${{ needs.images.outputs.web }}")
	// The second one signs the checksums of the archives, which are built after this job.
	if strings.Count(text, "id-token: write") != 2 || strings.Contains(sign, "continue-on-error") {
		t.Error("only the two signing jobs may request OIDC and they must fail on error")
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
	requireAll(t, name, tags, "needs: [images, publish]", `for image in "$SERVER" "$WEB"`,
		"LATEST: ${{ steps.line.outputs.latest }}", `if [ "$LATEST" = true ]`, ":latest", "imagetools create --prefer-index=false")
}

// The update check's key reaches the server's builds as a secret only, each
// build is checked before anything points at it, and the update service
// hears of the newest stable release last, from main.
func TestReleaseGivesTheServerItsUpdateCheckKey(t *testing.T) {
	const name, script = "release.yml", updateCheckScript
	text := readWorkflow(t, name)
	_, rest, _ := strings.Cut(text, "\n  images:\n")
	images, rest, _ := strings.Cut(rest, "\n  sign:\n")
	_, rest, _ = strings.Cut(rest, "\n  goreleaser:\n")
	archives, tags, _ := strings.Cut(rest, "\n  tag-images:\n")
	inOrder := func(job string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			_, after, found := strings.Cut(job, want)
			if !found {
				t.Fatalf("%s: missing, or out of order: %q", name, want)
			}
			job = after
		}
	}
	inOrder(images, "environment: release", script+"derive", "context: .", "secret-files: ${{ steps.update-check-key.outputs.secret }}",
		`docker run --rm --network none "$IMAGE" update-check > `, script+"image", "file: web.Dockerfile")
	inOrder(archives, script+"derive", "updatecheck/maskkey", `docker run --rm --network none --read-only --cap-drop ALL -v "$RUNNER_TEMP/cadenza-server:/cadenza-server:ro"`,
		`"$base" /cadenza-server update-check > `, script+"program", "goreleaser/goreleaser-action@")
	inOrder(tags, "Tag the signed images", "\n  announce:\n", "gh workflow run publish-update.yml --ref main")
	if n := strings.Count(images, "secret-files:"); n != 1 {
		t.Errorf("%d builds get the key, want the server's alone", n)
	}
	dockerfile, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(archives, `run: '"$RUNNER_TEMP/cadenza-server"`) || strings.Contains(archives, `          "$RUNNER_TEMP/cadenza-server"`) {
		t.Error("the built server runs beside the later steps instead of in a container")
	}
	requireAll(t, "Dockerfile", string(dockerfile), "RUN --mount=type=secret,id=update_check_key go run")
	requireAll(t, "publish-update.yml", readWorkflow(t, "publish-update.yml"), "SERVICE: https://updates.mutex.solutions/v1/cadenza\n",
		"permissions: {}", "permissions: {contents: read, id-token: write}")
}

const updateCheckScript = "python3 -I scripts/update-check-key.py "

// The master key is in the environment of four steps, each of which runs the
// script and nothing else.
func TestOnlyTheScriptGetsTheMasterKey(t *testing.T) {
	const binding = "          UPDATE_CHECK_MASTER: ${{ secrets.UPDATE_CHECK_MASTER }}\n"
	want := map[string]string{"images": "derive image", "goreleaser": "derive program"}
	for name, job := range workflowJobs(t, "release.yml") {
		var commands []string
		for _, step := range strings.Split(job, "\n      - ")[1:] {
			if !strings.Contains(step, "UPDATE_CHECK_MASTER") {
				continue
			}
			_, run, _ := strings.Cut(step, "\n        run: ")
			command, isScript := strings.CutPrefix(strings.TrimSpace(run), updateCheckScript)
			if !isScript || strings.Contains(command, "\n") || strings.Count(step, "UPDATE_CHECK_MASTER") != 2 ||
				!strings.Contains(step, "        env:\n"+binding) {
				t.Errorf("%s: more than the script, or not the secret: %s", name, step)
			}
			commands = append(commands, strings.Fields(command + " ")[0])
		}
		if got := strings.Join(commands, " "); got != want[name] {
			t.Errorf("%s: the script runs as %q with the master key, want %q", name, got, want[name])
		}
		if n := strings.Count(job, "UPDATE_CHECK_MASTER"); n != 2*len(commands) {
			t.Errorf("%s: the master key is outside a step", name)
		}
	}
}

// Telling the update service comes after the finished release, with no right
// but the one to start it, and can't turn the release red.
func TestReleaseIsDoneBeforeServersHearOfIt(t *testing.T) {
	jobs := workflowJobs(t, "release.yml")
	announce := jobs["announce"]
	requireAll(t, "release.yml announce", announce, "needs: tag-images\n", "if: needs.tag-images.outputs.latest == 'true'\n",
		"continue-on-error: true\n", "permissions:\n      actions: write\n    steps:")
	requireAll(t, "release.yml tag-images", jobs["tag-images"], "latest: ${{ steps.line.outputs.latest }}")
	for name, job := range jobs {
		if name != "announce" {
			requireNone(t, "release.yml "+name, job, "actions: write", "announce")
		}
	}
	for _, answer := range []string{"", "; exit 1"} { // a refused start is a warning
		calls, err := runStep(t, "release.yml", "announce", "Start publish-update.yml", map[string]string{"gh": `echo "$*" >> "$CALLS"` + answer}, "GITHUB_REF_NAME=v1.2.3")
		if err != nil || calls != "workflow run publish-update.yml --ref main --repo o/r -f version=1.2.3\n" {
			t.Errorf("gh %q: %v, %q", answer, err, calls)
		}
	}
}

// Servers show the published version to their admins, so a version without a
// stable release that is out must never get there.
func TestOnlyAStableReleaseIsPublishedToServers(t *testing.T) {
	const step = "The version is a stable release that is out"
	job := workflowJobs(t, "publish-update.yml")["publish"]
	check, _, found := strings.Cut(job, "- name: Tell the update service\n")
	if !found || !strings.Contains(check, "- name: "+step+"\n") || strings.Contains(check, "$SERVICE") {
		t.Error("the version must be checked before the update service hears of it")
	}
	requireAll(t, "publish-update.yml", job, "    if: github.ref == 'refs/heads/main'\n")
	for _, c := range []struct {
		version, gh string
		ok          bool
	}{
		{"1.2.3", "echo 'v1.2.3 draft=false prerelease=false'", true},
		{"1.2.3", "echo 'v1.2.3 draft=true prerelease=false'", false},
		{"1.2.3", "echo 'v1.2.3 draft=false prerelease=true'", false},
		{"9.9.9", "echo 'release not found' >&2; exit 1", false},
		{"1.2.3", "", false},
		{"1.2.3-rc.1", "echo 'v1.2.3-rc.1 draft=false prerelease=false'", false},
		{"v1.2.3", "echo 'vv1.2.3 draft=false prerelease=false'", false},
		{"", "echo 'v draft=false prerelease=false'", false},
		// Servers show no version like these (updatecheck/client.go).
		{"1.02.3", "echo 'v1.02.3 draft=false prerelease=false'", false},
		{"1.2.12345", "echo 'v1.2.12345 draft=false prerelease=false'", false},
	} {
		calls, err := runStep(t, "publish-update.yml", "publish", step, map[string]string{"gh": `echo "$1 $2 $3 $4 $5" >> "$CALLS"; ` + c.gh}, "VERSION="+c.version)
		if (err == nil) != c.ok {
			t.Errorf("%q with gh %q: %v", c.version, c.gh, err)
		}
		if want := "release view v" + c.version + " --repo o/r\n"; c.ok && calls != want {
			t.Errorf("%q: asked for %q, want %q", c.version, calls, want)
		}
	}
}

// The arm64 image can't be run where it is checked. Both platforms share the
// step that writes the key, because it stands before the platform's argument.
func TestEveryPlatformGetsTheSameUpdateCheckKey(t *testing.T) {
	body, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	_, stage, _ := strings.Cut(string(body), "\nFROM --platform=$BUILDPLATFORM golang:")
	stage, _, _ = strings.Cut(stage, "\nFROM ")
	key, platform := strings.Index(stage, "id=update_check_key"), strings.Index(stage, "ARG TARGET")
	if key < 0 || platform < key {
		t.Errorf("the key is at %d and the platform at %d of the server's stage", key, platform)
	}
}

func TestLaterReleaseJobsUseVerifiedCommit(t *testing.T) {
	requireAll(t, "android-release.yml", readWorkflow(t, "android-release.yml"),
		"outputs:\n      sha: ${{ steps.tag.outputs.sha }}", "id: tag", "sha: ${{ needs.preflight.outputs.sha }}")
	requireAll(t, "android.yml", readWorkflow(t, "android.yml"), "ref: ${{ inputs.sha || github.ref }}")
}

// The first job checks the tag from the default branch; the build takes the commit that check returned.
func TestPhoneBuildsTakeTheCheckedCommit(t *testing.T) {
	for _, name := range []string{"android-firebase.yml", "android-play.yml", "ios-testflight.yml"} {
		jobs := workflowJobs(t, name)
		def := strings.Index(jobs["prepare"], "ref: ${{ github.event.repository.default_branch }}")
		check := strings.Index(jobs["prepare"], "scripts/check-release-tag.sh")
		if def < 0 || check < def {
			t.Errorf("%s must run the tag check from the default branch", name)
		}
		requireAll(t, name+" prepare", jobs["prepare"], "id: tag", "sha: ${{ steps.tag.outputs.sha || github.sha }}")
		requireAll(t, name+" build", jobs["build"], "needs: prepare", "ref: ${{ needs.prepare.outputs.sha }}",
			"needs.prepare.result == 'success' && needs.prepare.outputs.build == 'true'")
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
		{"v0.3.5", "0.3.5", `"0.3.5"`, "0.3.5"}, // a patch with a build of its own
		{"v0.4.0-rc.1", "0.4.0", `"0.4.0"`, "0.4.0"},
		{"v0.3.3", "0.3.3", `{"policy": "appVersion"}`, "0.3.3"}, // a tag from before
		{"v0.3.5", "0.3.4", `"0.3.3"`, ""},                       // the version was not raised
		{"v0.4.0", "0.4.0", `"0.3.3"`, "0.3.3"},                  // a new minor on the same native side
		{"v0.3.5", "0.3.5", `"0.3.6"`, ""},
		{"v0.3.5", "0.3.5", `"0.4.0"`, ""},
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

// Nothing is built or published before the tag's version was found in app.json.
// The whole step is compared, so that no condition can skip it.
func TestReleaseStopsWhenTheAppHasAnotherVersion(t *testing.T) {
	jobs := workflowJobs(t, "release.yml")
	requireAll(t, "release.yml verify", jobs["verify"], "\n      - name: The phone app's versions fit the tag\n"+
		"        env:\n          REF: ${{ github.ref_name }}\n        run: sh scripts/check-update-tag.sh runtime .\n\n")
	for job, needs := range map[string]string{"web": "verify", "images": "[verify, web]"} {
		requireAll(t, "release.yml "+job, jobs[job], "    needs: "+needs+"\n")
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

// security-gate is a required check: whatever keeps it from running blocks
// every pull request, and whatever lets it pass without a scan lets a
// vulnerability in.
func TestSecurityGate(t *testing.T) {
	text := readWorkflow(t, "security-scan.yml")
	head, jobs, _ := strings.Cut(text, "\njobs:\n")
	requireAll(t, "security-scan.yml", head, "\n  pull_request:\n", "\n  merge_group:\n", "\n  schedule:\n",
		"push:\n    branches: [main, \"release/v[0-9]+.[0-9]+\"]", "permissions:\n  contents: read\n")
	gate, writers, ok := strings.Cut(jobs, "\n  report:\n")
	if !ok || strings.Contains(head, "paths") {
		t.Fatal("security-scan.yml: want no path filter, and the job report after security-gate")
	}
	// The whole step, from its name to the empty line after it, so that a
	// condition fits nowhere.
	requireAll(t, "security-gate", gate, "  security-gate:\n    name: security-gate\n",
		"- name: Scan\n        env:\n          IMAGES: ${{ steps.images.outputs.names }}\n        run: |\n"+
			"          read -ra images <<< \"$IMAGES\"\n          scripts/security-scan.sh lockfiles \"${images[@]}\"\n\n",
		"- name: Images to scan\n        id: images\n        env:\n",
		"changes -base \"$BASE\" > \"$RUNNER_TEMP/areas.txt\" ;;\n            *) go run ./cmd/cadenza-check changes -all > \"$RUNNER_TEMP/areas.txt\" ;;\n          esac\n"+
			"          if grep -qE '^(go|web)=true$' \"$RUNNER_TEMP/areas.txt\"; then\n            echo 'names=cadenza:scan cadenza-web:scan' >> \"$GITHUB_OUTPUT\"\n")
	requireAll(t, "report", writers, "    needs: [security-gate, release-branch]\n",
		"always() && (needs.security-gate.result != 'success' || !contains('success skipped', needs.release-branch.result)) &&")
	for _, never := range []string{"\n    if:", "\n    needs:", "continue-on-error", "permissions:"} {
		if strings.Contains(gate, never) {
			t.Errorf("security-gate has %q", never)
		}
	}
	if strings.Contains(writers, "uses:") {
		t.Error("a job with a write token runs an action or checks out code")
	}
}

func TestSecurityScan(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("needs jq")
	}
	pkg, err := os.ReadFile("../../client/package.json")
	if err != nil {
		t.Fatal(err)
	}
	pin := regexp.MustCompile(`"packageManager": "pnpm@([\d.]+)`).FindSubmatch(pkg)
	if pin == nil {
		t.Fatal("client/package.json pins no pnpm")
	}
	fresh := time.Now().UTC().Format(time.RFC3339Nano)
	const all = ".github/tools/firebase-tools/package-lock.json .github/tools/wrangler/package-lock.json client/apps/mobile/Gemfile.lock client/pnpm-lock.yaml go.mod"
	for _, c := range []struct {
		name, updated, read, pnpm, blocks string
		ok                                bool
	}{
		{"nothing to fix", fresh, all, "pnpm", "none", true},
		{"a lockfile finding with a fix", fresh, all, "pnpm", "lockfiles", false},
		{"a pnpm finding with a fix", fresh, all, "pnpm", "pnpm", false},
		{"an image finding with a fix", fresh, all, "pnpm", "image", false},
		{"a lockfile not read", fresh, "client/pnpm-lock.yaml go.mod", "pnpm", "none", false},
		{"pnpm not read", fresh, all, "other", "none", false},
		{"an old database", "2026-01-01T00:00:00.5Z", all, "pnpm", "none", false},
		{"no database", "", all, "pnpm", "none", false},
	} {
		// Stands in for trivy: writes the report, and fails when it is asked to
		// block, or called with other arguments or settings than these. Every
		// flag here is part of what the scan blocks.
		fake := `#!/bin/sh
args=$*
target=${args%% --config *}
flags=${args#"$target"}
case $target in
version) echo '{"VulnerabilityDB": {"UpdatedAt": "` + c.updated + `"}}'; exit ;;
convert) exit ;;
image) [ "$flags" = " --config  --download-db-only" ]; exit ;;
"fs --include-dev-deps --skip-dirs **/node_modules .") name=lockfiles ;;
"fs /"*/pnpm) name=pnpm; grep -qF '"version": "` + string(pin[1]) + `"' "${target#fs }/package-lock.json" || exit 2 ;;
"image --image-src docker cadenza:scan") name=image ;;
*) exit 2 ;;
esac
settings="TRIVY_DISABLE_TELEMETRY=true TRIVY_IGNOREFILE=.trivyignore.yaml TRIVY_QUIET=true TRIVY_SCANNERS=vuln TRIVY_SKIP_VERSION_CHECK=true "
case $flags in
" --config  --skip-db-update --show-suppressed --format json --output /"*)
	for file; do :; done
	printf '%s\n' ` + c.read + ` | jq -R '{Target: ., Class: "lang-pkgs", Packages: [{Name: "` + c.pnpm + `"}]}' |
		jq -s '{Metadata: {OS: {Family: "debian"}}, Results: (. + [{Class: "os-pkgs", Packages: [{}]}])}' >"$file" ;;
" --config  --skip-db-update --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1")
	settings="TRIVY_DISABLE_TELEMETRY=true TRIVY_EXIT_ON_EOL=1 ${settings#* }"
	[ "$name" != ` + c.blocks + ` ] || exit 1 ;;
*) exit 2 ;;
esac
[ "$(env | grep '^TRIVY_' | LC_ALL=C sort | tr '\n' ' ')" = "$settings" ]
`
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "trivy"), []byte(fake), 0o755); err != nil { //nolint:gosec // a program for this test
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "../../scripts/security-scan.sh", "lockfiles", "cadenza:scan")
		// Not the caller's whole environment: it may have Trivy settings.
		cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
		if out, err := cmd.CombinedOutput(); (err == nil) != c.ok {
			t.Errorf("%s: %v\n%s", c.name, err, out)
		}
	}
}

// Every exception of the scan names one vulnerability, exact files and package
// versions, a reason and a near end. Trivy itself takes one without them.
func TestScanExceptions(t *testing.T) {
	body, err := os.ReadFile("../../.trivyignore.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkExceptions(string(body)); err != nil {
		t.Error(err)
	}
	soon := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	good := "vulnerabilities:\n  - id: CVE-2026-12345\n    paths:\n      - go.mod\n    purls:\n      - pkg:golang/x/y@v1.2.3\n" +
		"    statement: No release has the fix; we never call it.\n    expired_at: " + soon + "\n"
	for text, ok := range map[string]bool{
		"vulnerabilities: []\n": true,
		good:                    true,
		strings.Replace(good, "CVE-2026-12345", "CVE-2026-*", 1):     false,
		strings.Replace(good, "- go.mod", "- \"**/go.mod\"", 1):      false,
		strings.Replace(good, "@v1.2.3", "", 1):                      false,
		strings.Replace(good, "    paths:\n      - go.mod\n", "", 1): false,
		good[:strings.Index(good, "    statement")]:                  false,
		good[:strings.Index(good, "    expired_at")]:                 false,
		strings.Replace(good, soon, "2099-01-01", 1):                 false,
		good + "licenses:\n  - id: MIT\n":                            false,
	} {
		if err := checkExceptions(text); (err == nil) != ok {
			t.Errorf("%v, want ok %t:\n%s", err, ok, text)
		}
	}
}

var (
	exception = `  - id: (?:CVE-\d{4}-\d{4,}|GHSA(?:-[0-9a-z]{4}){3}|GO-\d{4}-\d{4,})\n` +
		`    paths:\n(?:      - [\w./-]+\n)+` +
		`    purls:\n(?:      - pkg:[\w./%+-]+@[\w.%+-]+\n)+` +
		`    statement: .{20,}\n` +
		`    expired_at: (?:\d{4}-\d\d-\d\d)\n`
	exceptions = regexp.MustCompile(`^(?:#.*\n)*vulnerabilities:(?: \[\]\n|\n(?:` + exception + `)+)$`)
	expiry     = regexp.MustCompile(`(?m)^    expired_at: (.*)$`)
)

func checkExceptions(text string) error {
	if !exceptions.MatchString(text) {
		return errors.New(".trivyignore.yaml: an exception has, in this order, id, paths and purls without wildcards, statement and expired_at, and nothing else")
	}
	for _, m := range expiry.FindAllStringSubmatch(text, -1) {
		end, err := time.Parse(time.DateOnly, m[1])
		if err != nil {
			return err
		}
		if time.Until(end) > 90*24*time.Hour {
			return errors.New(".trivyignore.yaml: " + m[1] + " is more than 90 days ahead")
		}
	}
	return nil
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
