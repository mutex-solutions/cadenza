package spec

import (
	"strings"
	"testing"
)

func TestVersionOlder(t *testing.T) {
	cases := map[[2]string]bool{{"0.1.0", "0.2.0"}: true, {"0.2.0", "0.1.9"}: false, {"v1.0.0", "1.0.0"}: false, {"dev", "9.9.9"}: false,
		{"1.2", "1.2.1"}: true, {"1.10.0", "1.9.0"}: false, {"1.0.0", ""}: false, {"", "0.1.0"}: true, {"0.2.0-rc.1", "0.2.0"}: false}
	for c, want := range cases {
		if got := VersionOlder(c[0], c[1]); got != want {
			t.Errorf("VersionOlder(%q, %q) = %v", c[0], c[1], got)
		}
	}
}

func TestReleaseNewer(t *testing.T) {
	cases := map[[2]string]bool{{"0.3.0", "0.2.9"}: true, {"0.2.9", "0.2.1"}: false, {"1.0.0", "0.9.0"}: true, {"dev", "0.1.0"}: false,
		{"0.3.0", "dev"}: false, {"0.3.0", ""}: false, {"v0.3.0", "0.2.0"}: true}
	for c, want := range cases {
		if got := ReleaseNewer(c[0], c[1]); got != want {
			t.Errorf("ReleaseNewer(%q, %q) = %v", c[0], c[1], got)
		}
	}
}

func TestCLIVersionOf(t *testing.T) {
	cases := map[string]string{"cadenza-cli/0.2.1": "0.2.1", "cadenza-cli/0.2.1 (linux)": "0.2.1", "curl/8.0": "", "cadenza-cli/": ""}
	for ua, want := range cases {
		got, ok := CLIVersionOf(ua)
		if got != want || ok != (want != "") {
			t.Errorf("CLIVersionOf(%q) = %q, %v", ua, got, ok)
		}
	}
}

// CLIs from before `cadenza upgrade` are told to run the installer; later
// ones are told to upgrade themselves.
func TestOutdatedCLIFix(t *testing.T) {
	msg, fix := OutdatedCLI("0.1.7", "0.3.0", "0.2.0")
	if msg != "this cadenza is 0.1.7; the server (0.3.0) needs 0.2.0 or newer" || !strings.Contains(fix, "install.sh | sh") {
		t.Fatalf("%q %q", msg, fix)
	}
	if _, fix := OutdatedCLI(UpgradeSince, "0.3.0", "0.2.0"); fix != "run: cadenza upgrade" {
		t.Fatalf("%q", fix)
	}
}
