package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

// nativeFile stands for the whole native side here: its content decides.
const nativeFile = "client/apps/mobile/native.txt"

func phone(version, runtime string) string {
	return `{"expo": {"version": "` + version + `", "runtimeVersion": "` + runtime + `"}}`
}

// The real one installs the phone app's packages; native-side.test.js and the
// run on a release branch cover it.
func sidesFromOneFile(t *testing.T) {
	t.Helper()
	before := nativeSides
	t.Cleanup(func() { nativeSides = before })
	nativeSides = func(b, a string) (patchrules.Side, patchrules.Side, error) {
		sides := [2]patchrules.Side{}
		for i, commit := range []string{b, a} {
			text, err := git("show", commit+":"+nativeFile)
			if err != nil {
				return nil, nil, err
			}
			sides[i] = patchrules.Side{"android/app/build.gradle": text}
		}
		return sides[0], sides[1], nil
	}
}

// Releases are squashed onto their branch, so the common ancestor of a branch
// and the release branch can be older than the last releases.
func TestPatchComparesWithTheReleaseOfThePhonesBuild(t *testing.T) {
	sidesFromOneFile(t)
	repo(t, map[string]string{patchrules.AppJSON: phone("0.3.3", "0.3.3"), nativeFile: "of v0.3.3"})
	commit := func(app, native string) {
		t.Helper()
		write(t, patchrules.AppJSON, app)
		write(t, nativeFile, native)
		gitT(t, "add", "-A")
		gitT(t, "commit", "-q", "--allow-empty", "-m", "x")
	}
	commit(phone("0.3.3", "0.3.3"), "of v0.3.3")
	gitT(t, "tag", "v0.3.3")
	gitT(t, "branch", "old")
	commit(phone("0.3.5", "0.3.5"), "of v0.3.5")
	gitT(t, "tag", "v0.3.5")
	// Like v0.3.4, which changed the native side and kept v0.3.3's name.
	commit(phone("0.3.6", "0.3.5"), "of v0.3.6")
	gitT(t, "tag", "v0.3.6")

	for name, c := range map[string]struct {
		app, native string
		code        int
		says        string
	}{
		"no native change":                                                         {phone("0.3.7", "0.3.5"), "of v0.3.5", 0, "nothing since v0.3.5"},
		"a native change under the old name":                                       {phone("0.3.7", "0.3.5"), "new", 1, "build.gradle changed"},
		"a native change and the version forgotten":                                {phone("0.3.5", "0.3.5"), "new", 1, "build.gradle changed"},
		"a native change in a build of its own":                                    {phone("0.3.7", "0.3.7"), "new", 0, "v0.3.7 is a native build of its own"},
		"a build that is not named after its patch":                                {phone("0.3.7", "0.3.8"), "new", 1, "expo.runtimeVersion is 0.3.8"},
		"an older build's name on a newer native side":                             {phone("0.3.7", "0.3.3"), "of v0.3.5", 1, "build.gradle changed"},
		"a new minor, also without a native change":                                {phone("0.4.0", "0.4.0"), "of v0.3.5", 0, "v0.4.0 starts a minor"},
		"a new minor that changes the native side, too":                            {phone("0.4.0", "0.4.0"), "new", 0, "v0.4.0 starts a minor"},
		"the native side of the release before, also when that kept an older name": {phone("0.3.7", "0.3.7"), "of v0.3.6", 1, "nothing native changed since v0.3.6. Set it back to 0.3.5"},
		"a patch of an older line with its own new name":                           {phone("0.3.4", "0.3.4"), "of v0.3.3", 1, "Set it back to 0.3.3"},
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
