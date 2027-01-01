//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// node tidies what is written in a link too: a ".." there takes a link before it away.
func TestNodeTidiesWhatIsWrittenInALink(t *testing.T) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	node, perl := file(t, bin, "node", "fixture"), file(t, bin, "perl", "fixture")
	folder(t, dir, "deep", "in")
	folder(t, dir, "h")
	file(t, dir, "deep/s", "#!"+node+"\n")
	file(t, dir, "h/s", "#!"+node+"\n")
	for name, to := range map[string]string{
		"h/lnk": "../deep/in", "h/z": "lnk/../s", "h/twice": "z", "h/whole": dir + "/h/lnk/../s",
		"h/fine": "../h/../deep/s", "far": "h", "h/up": "lnk/..",
	} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, clear := range map[string]bool{"h/z": false, "h/twice": false, "h/whole": false, "far/z": false, "h/up/s": false, "h/fine": true, "far/fine": true} {
		for _, plan := range []keywire.Request{
			{Program: node, Argv: []string{"node", "./" + name}, Folder: dir},
			{Program: perl, Argv: []string{"perl", "./" + name}, Folder: dir},
			{Program: "/usr/bin/env", Argv: []string{"env", "./" + name}, Folder: dir},
			{Program: filepath.Join(dir, name), Argv: []string{"./" + name}, Folder: dir},
		} {
			files, err := Look(plan)
			files.Close()
			if (err == nil) != clear {
				t.Errorf("%q: %v, want it clear: %t", plan.Argv, err, clear)
			}
		}
	}
}

// The same for a name on the way that isn't UTF-8, and for a link that is changed after the look.
func TestNodeReadsEachLinkOnTheWay(t *testing.T) {
	dir := wholeDir(t)
	node := file(t, folder(t, dir, "bin"), "node", "fixture")
	folder(t, dir, "deep", "in")
	folder(t, dir, "h")
	file(t, dir, "deep/s", "fixture")
	file(t, dir, "h/s", "fixture")
	link := func(to, name string) {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, name))
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	link("../deep/in", "h/lnk")
	link("../deep/s", "h/z")
	files := looked(t, keywire.Request{Program: node, Argv: []string{"node", "./h/z"}, Folder: dir})
	link("lnk/../s", "h/z")
	if files.Same() {
		t.Error("h/z: node reads another file in it now, unseen")
	}
	link("deep/in", "lnk")
	link("deep/s", "s")
	files = looked(t, keywire.Request{Program: node, Argv: []string{"node", "lnk/../s"}, Folder: dir})
	link("h/s", "s")
	if files.Same() {
		t.Error("lnk/../s: node starts at s, which leads elsewhere now, unseen")
	}
	if !onDisk("m\xff") {
		return
	}
	link("deep/s", "m\xff")
	link("m\xff", "a")
	files, err := Look(keywire.Request{Program: node, Argv: []string{"node", "./a"}, Folder: dir})
	files.Close()
	if err == nil {
		t.Error("a leads through a name that isn't UTF-8, and is accepted")
	}
}
