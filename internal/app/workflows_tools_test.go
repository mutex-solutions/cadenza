// The installers' own jobs: where each installer is tried on the system it is for.
package app

import (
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
		"sh scripts/test-install.sh\n", "sh scripts/test-install-server.sh\n", "sh scripts/test-install-docker.sh\n",
		"CADENZA_VERSION: v0.3.5\n", "sh install.sh ", "sh install-server.sh --yes --no-service --no-cli ",
		"grep -q 'Signature verified' \"$RUNNER_TEMP/install.log\"", "grep -q 'Signature verified' \"$RUNNER_TEMP/server.log\"")
	win := workflowJobs(t, "windows-installer.yml")["install"]
	requireAll(t, "windows-installer.yml", win, "shell: [powershell, pwsh]", "& ./scripts/test-install.ps1\n",
		"CADENZA_VERSION: v0.3.5\n", "& ./install.ps1 ", "-Pattern \"Signature verified\"")
	for name, job := range map[string]string{"macos.yml": mac, "windows-installer.yml": win} {
		if strings.Contains(job, "CADENZA_SKIP") {
			t.Errorf("%s installs with a check switched off", name)
		}
	}
}
