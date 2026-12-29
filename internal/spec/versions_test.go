package spec

import (
	"strings"
	"testing"
)

func TestVersionOlder(t *testing.T) {
	cases := map[[2]string]bool{{"0.1.0", "0.2.0"}: true, {"0.2.0", "0.1.9"}: false, {"v1.0.0", "1.0.0"}: false, {"dev", "9.9.9"}: false,
		{"1.2", "1.2.1"}: true, {"1.10.0", "1.9.0"}: false, {"1.0.0", ""}: false, {"", "0.1.0"}: true, {"0.2.0-rc.1", "0.2.0"}: false,
		{"f8a38eb", "0.1.0"}: false, {"af3c9d1-dirty", "0.1.0"}: false}
	for c, want := range cases {
		if got := VersionOlder(c[0], c[1]); got != want {
			t.Errorf("VersionOlder(%q, %q) = %v", c[0], c[1], got)
		}
	}
}

func TestFromCommit(t *testing.T) {
	for v, want := range map[string]bool{"v0.3.3-43-g05ab2949": true, "v0.3.3-1-g05ab2949-dirty": true, "v0.4.0-rc.1-2-gabcdef0": true,
		"v0.3.3": false, "0.4.0-rc.1": false, "v0.3.3-dirty": false, "dev": false, "": false} {
		if FromCommit(v) != want {
			t.Errorf("FromCommit(%q) = %v", v, !want)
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

func TestReleaseOlder(t *testing.T) {
	inOrder := []string{"0.3.9", "0.4.0-alpha", "0.4.0-alpha.1", "0.4.0-beta", "0.4.0-rc.1", "0.4.0-rc.2", "0.4.0-rc.10", "0.4.0", "v0.4.1-rc.1", "0.10.0"}
	for i, a := range inOrder {
		for j, b := range inOrder {
			if got := ReleaseOlder(a, b); got != (i < j) {
				t.Errorf("ReleaseOlder(%q, %q) = %v", a, b, got)
			}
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

// Versions reach download URLs and printed commands: only strict release
// numbers pass.
func TestValidVersion(t *testing.T) {
	for _, v := range []string{"0.2.1", "v0.2.1", "10.20.30", "0.2.1-rc.1", "1.0.0-beta", "0.0.0", "1.0.0-rc.10", "1.0.0-0a"} {
		if !ValidVersion(v) {
			t.Errorf("%q must be valid", v)
		}
	}
	for _, v := range []string{"", "dev", "0.2", "0/../../../../../evil/repo/releases/download/v1", "0.2.1/../x", "0.2.1/x",
		"0.2.1%2F..", "0.2.1?x=1", "0.2.1#x", "0.2.1-", "0.2.1-a/b", " 0.2.1", "0.2.1\n", "0.2.01", "00.2.1", "0.02.1", "0.2.1-rc.01", "0.2.1-rc..1"} {
		if ValidVersion(v) {
			t.Errorf("%q must be refused", v)
		}
	}
}

func TestServerVersionNeverReachesTheFix(t *testing.T) {
	evil := "0/../../../../../evil/repo/releases/download/v1"
	msg, fix := NewerCLI("0.3.0", evil)
	if strings.Contains(msg+fix, "evil") || strings.Contains(fix, "--version") {
		t.Fatalf("%q %q", msg, fix)
	}
	msg, _ = OutdatedCLI("0.1.7", "x#y", "0.2.0?z")
	if strings.ContainsAny(msg, "#?") {
		t.Fatalf("%q", msg)
	}
}

func TestReleaseOf(t *testing.T) {
	for v, want := range map[string]string{"v0.3.3-43-g05ab2949": "v0.3.3", "0.4.0-rc.1-2-gabcdef1-dirty": "0.4.0-rc.1", "0.3.3": "0.3.3", "dev": "dev", "": ""} {
		if got := ReleaseOf(v); got != want {
			t.Errorf("ReleaseOf(%q) = %q, want %q", v, got, want)
		}
	}
}
