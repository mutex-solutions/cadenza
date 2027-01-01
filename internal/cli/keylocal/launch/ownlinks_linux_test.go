package launch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A link into /proc/self leads the one who looks to a file of its own, and the program
// to another: such a script or program is refused, and an argument isn't taken for known.
func TestALinkToWhatEachProcessHasIsRefused(t *testing.T) {
	dir := wholeDir(t)
	from, work, bin := folder(t, dir, "from"), folder(t, dir, "work"), folder(t, dir, "bin")
	node, sh := file(t, bin, "node", "fixture"), file(t, bin, "sh", "fixture")
	for _, in := range []string{from, work} {
		file(t, in, "x", "#!"+sh+"\n")
	}
	t.Chdir(from)
	for name, to := range map[string]string{
		"whole": "/proc/self/cwd/x", "thread": "/proc/thread-self/cwd/x", "folder": "/proc/self/cwd", "twice": "whole", "open": "/dev/fd/0", "own": "x",
		"relative": filepath.Join("../../../../../../../../../../../../../../..", "proc/self/cwd/x"),
	} {
		if err := os.Symlink(to, filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, clear := range map[string]bool{"whole": false, "thread": false, "folder/x": false, "twice": false, "open": false, "relative": false, "own": true, "x": true} {
		for _, plan := range []keywire.Request{
			{Program: node, Argv: []string{"node", "./" + name}},
			{Program: sh, Argv: []string{"sh", "./" + name}},
			{Program: "/usr/bin/env", Argv: []string{"env", "./" + name}},
			{Program: filepath.Join(work, name), Argv: []string{"./" + name}},
		} {
			plan.Folder = work
			files, err := Look(plan)
			files.Close()
			var unsure *UnsureStartError
			if (err == nil) != clear || err != nil && !errors.As(err, &unsure) && !errors.Is(err, errNoProgram) {
				t.Errorf("%q: %v, want it clear: %t", plan.Argv, err, clear)
			}
		}
	}
	files := looked(t, keywire.Request{Program: "/bin/true", Argv: []string{"true", "./whole"}, Folder: work})
	for _, f := range files {
		if f.Path == filepath.Join(work, "whole") {
			t.Errorf("an argument is taken for a file that the program doesn't get: %+v", f)
		}
	}
}

// node 26 follows what is written in a link as the system does, earlier ones tidy it: a
// path that is another file for one of them is refused.
func TestNodeOfEachVersionComesToTheSameFile(t *testing.T) {
	dir := wholeDir(t)
	node := file(t, folder(t, dir, "bin"), "node", "fixture")
	folder(t, dir, "deep", "in")
	folder(t, dir, "far", "in")
	folder(t, dir, "far", "deep")
	file(t, dir, "deep/s", "fixture")
	file(t, dir, "far/deep/s", "another")
	for name, to := range map[string]string{"lnk": "deep/in", "q": "far/in", "s": "q/../deep/s"} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	var unsure *UnsureStartError
	files, err := Look(keywire.Request{Program: node, Argv: []string{"node", "lnk/../s"}, Folder: dir})
	files.Close()
	if !errors.As(err, &unsure) || unsure.Why != OddPath {
		t.Errorf("%v, want it refused", err)
	}
}
