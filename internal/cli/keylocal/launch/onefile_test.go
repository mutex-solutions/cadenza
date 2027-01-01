//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// node is given a whole path as it stands, also one through a folder that is a link,
// and what it tidies a path to may lead elsewhere, now or after the look.
func TestWhatNodeTidiesAPathToLeadsToTheSameFile(t *testing.T) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	node, perl := file(t, bin, "node", "fixture"), file(t, bin, "perl", "fixture")
	body := "#!" + node + "\n"
	nice := file(t, bin, "nice", "fixture")
	file(t, bin, "tool", body)
	folder(t, dir, "deep", "in")
	file(t, dir, "deep/s", body)
	file(t, dir, "s", body)
	file(t, dir, "t", body)
	link := func(to, name string) {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, name))
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	link("deep/in", "work")
	link("s", "link")
	if err := os.Link(filepath.Join(dir, "deep/s"), filepath.Join(dir, "x\v")); err != nil {
		t.Fatal(err)
	}
	folder(t, dir, "hard")
	link("../deep/in", "hard/lnk")
	link("../x\v", "hard/s")
	work := filepath.Join(dir, "work")
	for _, c := range []struct {
		from, program string
		argv          []string
		clear         bool
	}{
		{work, node, []string{"node", work + "/../s"}, false},
		{work, perl, []string{"perl", work + "/../s"}, false},
		{work, perl, []string{"perl", "../s"}, true},
		{work, nice, []string{"nice", "tool"}, true},
		{work, "/usr/bin/env", []string{"env", work + "/../s"}, false},
		{work, work + "/../s", []string{"../s"}, false},
		{work, node, []string{"node", "../s"}, true},
		{work, "/usr/bin/env", []string{"env", "../s"}, true},
		{filepath.Join(dir, "hard"), node, []string{"node", "lnk/../s"}, false},
	} {
		files, err := Look(keywire.Request{Program: c.program, Argv: c.argv, Folder: c.from})
		files.Close()
		if (err == nil) != c.clear {
			t.Errorf("%q in %s: %v, want it clear: %t", c.argv, c.from, err, c.clear)
		}
	}
	files := looked(t, keywire.Request{Program: perl, Argv: []string{"perl", "./link"}, Folder: dir})
	link("t", "link")
	if files.Same() {
		t.Error("perl ./link: it leads to another file now, unseen")
	}
}
