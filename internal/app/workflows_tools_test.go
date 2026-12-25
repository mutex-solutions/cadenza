// The installers' own jobs: where each installer is tried on the system it is for.
package app

import (
	"os"
	"strings"
	"testing"
)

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
		"  pull_request:\n    paths:\n      - install.ps1\n      - scripts/test-install.ps1\n      - .github/workflows/windows-installer.yml\n", "  workflow_dispatch:\n")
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
	for name, job := range map[string]string{"macos.yml": mac, "windows-installer.yml": win} {
		if strings.Contains(job, "CADENZA_SKIP") {
			t.Errorf("%s installs with a check switched off", name)
		}
	}
}
