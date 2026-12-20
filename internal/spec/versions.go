package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// Version headers. Every /api/v1 response carries them, so a CLI or an app
// learns the server's version, and the oldest of each it still serves, from
// whatever call it makes.
const (
	HeaderServerVersion = "Cadenza-Server-Version"
	HeaderMinCLIVersion = "Cadenza-Min-Cli-Version"
	HeaderMinAppVersion = "Cadenza-Min-App-Version"
)

// CLIUserAgent starts the User-Agent of every CLI request, followed by the
// CLI's version: "cadenza-cli/0.2.1". The server reads the version from it.
const CLIUserAgent = "cadenza-cli/"

// How to update the CLI. UpgradeSince is the first release whose CLI has
// `cadenza upgrade`; older ones are told to run the installer again.
const (
	UpgradeCommand = "cadenza upgrade"
	UpgradeSince   = "0.1.8"
	ReinstallHint  = "curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh " +
		"(Homebrew: brew upgrade cadenza; Windows: irm https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.ps1 | iex)"
)

// CLIVersionOf returns the CLI version in a User-Agent, or false when the
// request did not come from the CLI.
func CLIVersionOf(userAgent string) (string, bool) {
	v, ok := strings.CutPrefix(userAgent, CLIUserAgent)
	if !ok || v == "" {
		return "", false
	}
	if i := strings.IndexByte(v, ' '); i >= 0 {
		v = v[:i]
	}
	return v, true
}

// releaseVersion is a release number as tags carry it, without the "v":
// 0.2.1 or 0.2.1-rc.1. Nothing else may reach a download URL or a command
// the CLI prints, since both come from outside (a flag, a server header).
var releaseVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)

// ValidVersion reports whether v ("0.2.1", "v0.2.1", "0.2.1-rc.1") is a
// strict release number. Paths, slashes, escapes, queries and fragments
// ("0/../../x", "0%2F", "1.0.0?x", "1.0.0#x") are not.
func ValidVersion(v string) bool { return releaseVersion.MatchString(strings.TrimPrefix(v, "v")) }

// shown is v for a message, or "an unknown version" when v is not a strict
// release number: a server's version header never puts text of its
// choosing into what the CLI prints.
func shown(v string) string {
	if ValidVersion(v) {
		return v
	}
	return "an unknown version"
}

// OutdatedCLI is the message and fix for a CLI older than the server
// accepts. The fix is the one command that updates that CLI.
func OutdatedCLI(cli, server, minimum string) (msg, fix string) {
	msg = fmt.Sprintf("this cadenza is %s; the server (%s) needs %s or newer", shown(cli), shown(server), shown(minimum))
	if VersionOlder(cli, UpgradeSince) {
		return msg, "update cadenza: " + ReinstallHint
	}
	return msg, "run: " + UpgradeCommand
}

// NewerCLI is the message and fix for a CLI from a later release than the
// server: calls the server does not know yet fail until one side moves.
func NewerCLI(cli, server string) (msg, fix string) {
	msg = fmt.Sprintf("this cadenza (%s) is newer than the server (%s)", shown(cli), shown(server))
	if !ValidVersion(server) {
		return msg, "ask whoever runs the server to upgrade it"
	}
	return msg, fmt.Sprintf("ask whoever runs the server to upgrade it, or match it: %s --version %s", UpgradeCommand, strings.TrimPrefix(server, "v"))
}

// VersionOlder reports whether dotted version v ("0.3.1", "v0.3.1") is older
// than minimum. A development build ("dev", or a bare commit hash from
// `git describe --always` without tags) or an empty minimum is never older;
// an empty v is older than any release.
func VersionOlder(v, minimum string) bool {
	// A build from a commit ("f8a38eb") is a development build, never older.
	if v == "dev" || minimum == "" || (v != "" && !isRelease(v)) {
		return false
	}
	pv, pm := strings.Split(strings.TrimPrefix(v, "v"), "."), strings.Split(strings.TrimPrefix(minimum, "v"), ".")
	return compareVersions(pv, pm, max(len(pv), len(pm))) < 0
}

// ReleaseNewer reports whether v is from a later release line (major.minor)
// than other. Patch releases of one line work with each other.
func ReleaseNewer(v, other string) bool {
	if !isRelease(v) || !isRelease(other) {
		return false
	}
	return compareVersions(strings.Split(strings.TrimPrefix(v, "v"), "."), strings.Split(strings.TrimPrefix(other, "v"), "."), 2) > 0
}

// isRelease is true for a version that starts with a number ("0.2.1"), not
// "dev" or a commit hash build.
func isRelease(v string) bool {
	v = strings.TrimPrefix(v, "v")
	return v != "" && v[0] >= '0' && v[0] <= '9' && strings.Contains(v, ".")
}

// compareVersions compares the first n numbers of two split versions: -1,
// 0 or 1.
func compareVersions(pa, pb []string, n int) int {
	for i := range n {
		x, y := versionPart(pa, i), versionPart(pb, i)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionPart is the leading number of part i ("1-rc.2" is 1), 0 if absent.
func versionPart(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n := 0
	for _, c := range parts[i] {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}
