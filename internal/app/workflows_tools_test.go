package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNightlyBenchRunsBothChecksEvenIfOneFails(t *testing.T) {
	job := workflowJobs(t, "bench.yml")["full"]
	before, after, found := strings.Cut(job, "- name: MCP calls and held waits\n")
	if !found || !strings.Contains(before, "cadenza-bench run -tier full") {
		t.Fatal("the full run must not depend on the MCP checks passing")
	}
	step, _, _ := strings.Cut(after, "\n      - ")
	requireAll(t, "nightly MCP", step, "if: ${{ !cancelled() && steps.size.outcome == 'success' }}",
		"TestMCPExchange", "cadenza-bench mcp -engine both")
}

// TestToolsAreLocked checks each tool it finds. The workflow must also use
// that copy, and neither directory may silently drop out of the check.
func TestWorkflowsUseTheLockedTools(t *testing.T) {
	for _, c := range []struct{ workflow, job, tool, binary string }{
		{"ci.yml", "web-pages", "wrangler", "WRANGLER=$PWD/node_modules/.bin/wrangler"},
		{"deploy-relay.yml", "relay", "wrangler", "WRANGLER=$PWD/node_modules/.bin/wrangler"},
		{"android-firebase.yml", "distribute", "firebase-tools", ".github/tools/firebase-tools/node_modules/.bin/firebase appdistribution:distribute"},
	} {
		t.Run(c.workflow, func(t *testing.T) {
			dir := ".github/tools/" + c.tool
			if _, err := os.Stat(filepath.Join("../..", dir, "package-lock.json")); err != nil {
				t.Fatal(err)
			}
			requireAll(t, c.job, workflowJobs(t, c.workflow)[c.job],
				"working-directory: "+dir, "npm ci --ignore-scripts", c.binary)
		})
	}
}

// Packages under firebase-tools 15 ask for majors whose known holes are closed
// only in later ones: package.json overrides them, and the lock file must not
// bring the old ones back.
func TestFirebaseToolsComeWithFixedPackages(t *testing.T) {
	body, err := os.ReadFile("../../.github/tools/firebase-tools/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(body, &lock); err != nil {
		t.Fatal(err)
	}
	for name, fixed := range map[string]int{"@opentelemetry/core": 2, "glob": 14, "tar": 8, "uuid": 11} {
		found := false
		for path, p := range lock.Packages {
			if path != "node_modules/"+name && !strings.HasSuffix(path, "/node_modules/"+name) {
				continue
			}
			found = true
			number, _, _ := strings.Cut(p.Version, ".")
			if major, err := strconv.Atoi(number); err != nil || major < fixed {
				t.Errorf("%s is %s, want %d or later", path, p.Version, fixed)
			}
		}
		if !found {
			t.Errorf("the lock file has no %s: is its override still needed?", name)
		}
	}
}

// A Mac checks signatures with the LibreSSL in /usr/bin, a Windows with its own
// PowerShell: the installers are tried there on a real release, never with the
// check switched off.
func TestInstallersAreTriedWhereTheyRun(t *testing.T) {
	mac := workflowJobs(t, "macos.yml")["installers"]
	requireAll(t, "macos.yml installers", mac,
		"export PATH=\"/usr/bin:/bin:/usr/sbin:/sbin:$PATH\"\n", "export PATH=\"/usr/bin:/bin:/usr/sbin:/sbin\"\n",
		"sh scripts/test-install-release.sh v0.3.5\n",
		"CADENZA_VERSION: v0.3.5\n", "sh install.sh ", "sh install-server.sh --yes --no-service --no-cli ",
		"grep -q 'Signature verified' \"$RUNNER_TEMP/install.log\"", "grep -q 'Signature verified' \"$RUNNER_TEMP/server.log\"")
	requireAll(t, "macos.yml installers: the real install runs also after failed tests", mac,
		"- name: Install the real v0.3.5\n        if: ${{ always() }}\n")
	// A Mac's archive names are also tried on Linux, where a pull request sees them.
	requireAll(t, "ci.yml", readWorkflow(t, "ci.yml"), "          CADENZA_TEST_AS=darwin sh scripts/test-install.sh\n")
	whole, err := os.ReadFile("../../.github/workflows/windows-installer.yml")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, "windows-installer.yml starts", string(whole),
		"  pull_request:\n    paths:\n      - install.ps1\n      - scripts/test-install.ps1\n      - .gitattributes\n      - .github/workflows/windows-installer.yml\n", "  workflow_dispatch:\n")
	// The test's own certificates: LibreSSL reads no variable in a settings file.
	signing, err := os.ReadFile("../../scripts/test-signing.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(signing), "${ENV::") {
		t.Error("scripts/test-signing.sh: a settings file with ${ENV::…} stops macOS's openssl")
	}
	win := workflowJobs(t, "windows-installer.yml")["install"]
	requireAll(t, "windows-installer.yml", win, "shell: [powershell, pwsh]", "& ./scripts/test-install.ps1\n",
		"CADENZA_VERSION: v0.3.5\n", "& ./install.ps1 ", "-Pattern \"Signature verified\"")
	requireAll(t, "windows-installer.yml: the real install runs also after failed tests", win,
		"- name: Install the real v0.3.5\n        if: ${{ always() }}\n")
	// The test runs with Windows PowerShell 5.1 too, on .NET Framework, and a
	// checkout on Windows must leave the real signature's files as they are.
	ps, err := os.ReadFile("../../scripts/test-install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	for _, newer := range []string{"DSASignatureFormat", "Start-ThreadJob"} {
		if strings.Contains(string(ps), newer) {
			t.Errorf("scripts/test-install.ps1 uses %s, which Windows PowerShell 5.1 lacks", newer)
		}
	}
	kept, err := os.ReadFile("../../.gitattributes")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, ".gitattributes", string(kept), "internal/selfupdate/testdata/goreleaser-checksums.txt -text\n",
		"internal/selfupdate/testdata/goreleaser-checksums.txt.sigstore.json -text\n")
	for name, job := range map[string]string{"macos.yml": mac, "windows-installer.yml": win} {
		if strings.Contains(job, "CADENZA_SKIP") {
			t.Errorf("%s installs with a check switched off", name)
		}
	}
}

// apt was slow enough to use up a browser job's ten minutes: the system packages have a limit of their own and a
// second try, in one script, and every job that needs a browser installs it through that script.
func TestBrowserJobsInstallWithALimitAndASecondTry(t *testing.T) {
	out, err := exec.Command("sh", "../../scripts/test-ci-browsers.sh").CombinedOutput()
	if err != nil {
		t.Fatalf("scripts/test-ci-browsers.sh: %v\n%s", err, out)
	}
	for workflow, steps := range map[string][]string{
		"ci.yml": {
			"        run: ../../../scripts/ci-browsers.sh chromium firefox\n",
			"        working-directory: client/e2e\n        run: ../../scripts/ci-browsers.sh chromium webkit firefox\n",
		},
		"e2e-together.yml": {"        working-directory: client/e2e\n        run: ../../scripts/ci-browsers.sh chromium\n"},
	} {
		text := readWorkflow(t, workflow)
		requireAll(t, workflow, text, steps...)
		if strings.Contains(text, "playwright install") {
			t.Errorf("%s installs a browser without scripts/ci-browsers.sh", workflow)
		}
	}
}
