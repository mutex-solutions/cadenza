package app

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	onARelease  = "startsWith(github.base_ref || github.ref_name, 'release/v')"
	savesCaches = "github.ref == 'refs/heads/main' || startsWith(github.ref, 'refs/heads/release/v')"
)

// ciNeeds are the jobs each job of ci.yml waits for.
func ciNeeds(jobs map[string]string) map[string][]string {
	needs := map[string][]string{}
	for name, job := range jobs {
		if m := regexp.MustCompile(`(?m)^    needs: \[?([^\]\n]+)`).FindStringSubmatch(job); m != nil {
			needs[name] = strings.Split(m[1], ", ")
		}
	}
	return needs
}

// On a release branch a failed style check hid what the tests would have found, and each cost a run of its own.
func TestStyleChecksHideNoTestsOnAReleaseBranch(t *testing.T) {
	jobs := workflowJobs(t, "ci.yml")
	needs := ciNeeds(jobs)
	for _, lint := range []string{"lint-repo", "lint-go", "lint-web"} {
		beside := lint + "-beside"
		requireAll(t, lint, jobs[lint], "!"+onARelease+" }}\n", "    steps: &"+lint+"-steps\n")
		requireAll(t, beside, jobs[beside], onARelease+" }}\n", "    steps: *"+lint+"-steps\n")
		requireNone(t, beside, jobs[beside], "!"+onARelease, "continue-on-error")
		for name, before := range needs {
			if name != "ci-passed" && slices.Contains(before, beside) {
				t.Errorf("ci.yml %s waits for %s", name, beside)
			}
			// Without a status function a job is skipped along with the one it waits for.
			if name != "ci-passed" && slices.Contains(before, lint) {
				requireAll(t, name, jobs[name], "!cancelled() && !contains(needs.*.result, 'failure') &&")
			}
		}
	}
}

// A job that "CI passed" doesn't wait for can fail unseen.
func TestCIPassedWaitsForEveryJob(t *testing.T) {
	jobs := workflowJobs(t, "ci.yml")
	last := ciNeeds(jobs)["ci-passed"]
	for name := range jobs {
		if name != "ci-passed" && name != "quarantine" && !slices.Contains(last, name) {
			t.Errorf("ci.yml ci-passed does not wait for %s", name)
		}
	}
}

// The installers' tests take longer than the checks the other jobs wait for.
func TestNothingWaitsForTheInstallers(t *testing.T) {
	jobs := workflowJobs(t, "ci.yml")
	requireAll(t, "ci.yml installers", jobs["installers"], "sh scripts/test-install.sh\n", "scripts/test-install.ps1\n", "alerts_test.yml\n")
	for name, before := range ciNeeds(jobs) {
		if name != "ci-passed" && slices.Contains(before, "installers") {
			t.Errorf("ci.yml %s waits for the installers", name)
		}
	}
}

func TestEveryPlatformIsCompiled(t *testing.T) {
	requireAll(t, "ci.yml build", workflowJobs(t, "ci.yml")["build"], "goos: [linux, darwin, windows]\n",
		"GOARCH=amd64 go build -tags nodynamic ./...\n", "GOARCH=arm64 go build -tags nodynamic ./...\n")
}

// Gradle's caches take up to 3 GB each: one per commit pushed all others out of the repository's 10 GB, and release
// runs built everything anew.
func TestGradleCachesAreKeptOncePerLockFile(t *testing.T) {
	for workflow, key := range map[string]string{"android.yml": "gradle-apk-arm64-", "android-e2e.yml": "gradle-e2e-x86_64-"} {
		text := readWorkflow(t, workflow)
		requireNone(t, workflow, text, "github.sha }}")
		if n := strings.Count(text, "          key: "+key+"${{ hashFiles('client/pnpm-lock.yaml') }}\n"); n != 2 {
			t.Errorf("%s: %d steps with the key %s<lock file>, want one that saves and one that restores", workflow, n, key)
		}
		requireAll(t, workflow, text, "      - if: "+savesCaches+"\n        uses: actions/cache@",
			"      - if: ${{ !("+savesCaches+") }}\n        uses: actions/cache/restore@")
	}
}

// Main's runs are often stopped before they save: a release branch keeps the Go caches it finds missing.
func TestAReleaseBranchSavesMissingGoCaches(t *testing.T) {
	body, err := os.ReadFile("../../.github/actions/setup-go/action.yml")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, "setup-go", string(body),
		"    - if: "+savesCaches+"\n      id: mod\n      uses: actions/cache@",
		"      id: found\n      uses: actions/cache/restore@",
		"(startsWith(github.ref, 'refs/heads/release/v') && steps.found.outputs.cache-matched-key == ''))\n      uses: actions/cache@",
		"    - if: ${{ inputs.build-cache != '' && !("+savesCaches+") }}\n      uses: actions/cache/restore@")
}
