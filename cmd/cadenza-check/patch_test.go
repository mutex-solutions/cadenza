package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

const nativeFile = "client/apps/mobile/assets/images/icon.png"

func phone(version, runtime string) string {
	return `{"expo": {"version": "` + version + `", "runtimeVersion": "` + runtime + `"}}`
}

// Releases are squashed onto their branch, so the common ancestor of a branch
// and the release branch can be older than the last releases.
func TestPatchComparesWithTheReleaseOfThePhonesBuild(t *testing.T) {
	repo(t, map[string]string{
		patchrules.AppJSON:     phone("0.3.3", "0.3.3"),
		patchrules.PackageJSON: `{"dependencies": {"expo": "58.1.1"}}`,
		patchrules.Lockfile:    "importers:\n\npackages:\n\n  expo@58.1.1:\n\nsnapshots:\n",
		nativeFile:             "of v0.3.3",
	})
	commit := func(app, native string) {
		t.Helper()
		write(t, patchrules.AppJSON, app)
		write(t, nativeFile, native)
		gitT(t, "add", "-A")
		gitT(t, "commit", "-q", "--allow-empty", "-m", "x")
	}
	commit(phone("0.3.3", "0.3.3"), "of v0.3.3")
	gitT(t, "tag", "v0.3.3")
	commit(phone("0.3.4", "0.3.3"), "of v0.3.3")
	gitT(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitT(t, "branch", "old")
	commit(phone("0.3.5", "0.3.5"), "of v0.3.5")
	gitT(t, "tag", "v0.3.5")

	for name, c := range map[string]struct {
		app, native string
		code        int
		says        string
	}{
		"no native change":                             {phone("0.3.6", "0.3.5"), "of v0.3.5", 0, "nothing since v0.3.5"},
		"a native change under the old name":           {phone("0.3.6", "0.3.5"), "new", 1, nativeFile},
		"a native change and the version forgotten":    {phone("0.3.5", "0.3.5"), "new", 1, nativeFile},
		"a native change in a build of its own":        {phone("0.3.6", "0.3.6"), "new", 0, "v0.3.6 is not out yet"},
		"a build that is not named after its patch":    {phone("0.3.6", "0.3.7"), "new", 1, "expo.runtimeVersion is 0.3.7"},
		"an older build's name on a newer native side": {phone("0.3.6", "0.3.3"), "of v0.3.5", 1, nativeFile},
		"a new minor": {phone("0.4.0", "0.4.0"), "new", 0, "v0.4.0 is not out yet"},
	} {
		t.Run(name, func(t *testing.T) {
			gitT(t, "checkout", "-q", "--detach", "old")
			commit(phone("0.3.5", "0.3.5"), "of v0.3.5") // the release's files, without its commit
			commit(c.app, c.native)
			var out bytes.Buffer
			if code := run([]string{"patch"}, &out, &out); code != c.code || !strings.Contains(out.String(), c.says) {
				t.Errorf("code %d, want %d and %q:\n%s", code, c.code, c.says, out.String())
			}
		})
	}
}
