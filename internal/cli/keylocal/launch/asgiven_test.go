//go:build linux || darwin

package launch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A word is a path as it stands: nobody but a shell puts the folder in for $PWD.
// What is looked at is the file that runs.
func TestAWordIsNotReadAsAShellWould(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "s", "#!/bin/sh\necho another\n")
	for _, name := range []string{"$PWD", "${PWD}"} {
		script := file(t, folder(t, dir, name), "s", "#!/bin/sh\necho looked\n")
		for _, argv := range [][]string{{"sh", name + "/s"}, {"env", name + "/s"}} {
			program, err := exec.LookPath(argv[0])
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), program, argv[1:]...)
			cmd.Dir = dir
			if out, err := cmd.Output(); err != nil || string(out) != "looked\n" {
				t.Fatalf("%q runs another file: %q, %v", argv, out, err)
			}
			files := looked(t, keywire.Request{Program: program, Argv: argv, Folder: dir})
			if !files.Same() {
				t.Fatalf("%q isn't the same right away", argv)
			}
			file(t, filepath.Dir(script), "s", "#!/bin/sh\necho swapped\n")
			if files.Same() {
				t.Errorf("%q: the file that runs was swapped, unseen", argv)
			}
			file(t, filepath.Dir(script), "s", "#!/bin/sh\necho looked\n")
		}
	}
	if err := os.Remove(filepath.Join(dir, "$PWD", "s")); err != nil {
		t.Fatal(err)
	}
	files, err := Look(keywire.Request{Program: "/bin/sh", Argv: []string{"sh", "$PWD/s"}, Folder: dir})
	files.Close()
	var unsure *UnsureStartError
	if !errors.As(err, &unsure) {
		t.Errorf("sh $PWD/s with only ./s there: %v, want it refused", err)
	}
}

// node tidies the path of a script and takes blanks from its end, whoever starts it.
// So only a path that means the same file then is clear; others open it as it is.
func TestAScriptForNodeIsTheSameFileHoweverItsPathIsRead(t *testing.T) {
	dir := wholeDir(t)
	inside := folder(t, dir, "work")
	folder(t, inside, "sub", "in")
	bin := folder(t, dir, "bin")
	body := "#!" + file(t, bin, "node", "fixture") + "\n"
	file(t, bin, "perl", "fixture")
	file(t, bin, "sh", "fixture")
	for _, name := range []string{"s", "s\v", "s ", "s\x01", "sub/s", "../up", "a b", "sub/in/s", "s\u00a0"} {
		file(t, inside, name, body)
	}
	if err := os.Symlink("sub/in", filepath.Join(inside, "lnk")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("work", filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{inside, filepath.Join(dir, "other")} {
		for word, clear := range map[string]bool{
			"./s": true, "./a b": true, "../up": true, "lnk/s": true, "sub/../s": true, "sub//in/./s": true, "./s\u00a0": true, inside + "/s": true,
			"./s\v": false, "./s ": false, "./s\x01": false, "lnk/../s": false, inside + "/lnk/../s": false,
		} {
			for _, start := range [][]string{{filepath.Join(bin, "node"), word}, {"/usr/bin/env", word}, {filepath.Join(bin, "perl"), word}} {
				files, err := Look(keywire.Request{Program: start[0], Argv: start, Folder: from})
				files.Close()
				if (err == nil) != clear {
					t.Errorf("%q in %s: %v, want it clear: %t", start, from, err, clear)
				}
			}
			files, err := Look(keywire.Request{Program: filepath.Join(bin, "sh"), Argv: []string{"sh", word}, Folder: from})
			files.Close()
			if err != nil {
				t.Errorf("sh %q in %s, which opens the file as the system does: %v", word, from, err)
			}
		}
	}
}

// Where a link can't be followed to its end nobody is asked.
func TestLinksWithoutAnEndAreRefused(t *testing.T) {
	dir := wholeDir(t)
	for name, to := range map[string]string{"one": "two", "two": "one", "gone": "no-folder/x", "far": "loop/x", "loop": "loop"} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"one", "gone", "far"} {
		var unsure *UnsureStartError
		if err := notGiven(filepath.Join(dir, name), name); !errors.As(err, &unsure) || unsure.Word != name {
			t.Errorf("%s: %v, want it refused", name, err)
		}
	}
	if err := notGiven(file(t, dir, "own", "fixture"), "own"); err != nil {
		t.Errorf("a file of its own: %v", err)
	}
}

// pythonw is python without a window, on a Mac a program of its own.
func TestPythonwIsPython(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "s", "fixture")
	folder(t, dir, "pack")
	file(t, dir, "pack/__main__.py", "fixture")
	for _, name := range []string{"pythonw", "pythonw3", "pythonw3.14"} {
		program := file(t, folder(t, dir, "bin"), name, "fixture")
		for _, c := range []struct {
			words []string
			clear bool
		}{
			{[]string{"./s"}, true}, {[]string{"-u", "./s", "-x"}, true}, {[]string{"-Im", "pytest"}, true}, {[]string{"-Ic", "1"}, true},
			{[]string{"-m", "evil"}, false}, {[]string{"-c", "1"}, false}, {[]string{"pack"}, false}, {[]string{"-X", "dev", "./s"}, false},
		} {
			files, err := Look(keywire.Request{Program: program, Argv: append([]string{name}, c.words...), Folder: dir})
			files.Close()
			if (err == nil) != c.clear {
				t.Errorf("%s %q: %v, want it clear: %t", name, c.words, err, c.clear)
			}
		}
		if err := lookedAt(t, file(t, dir, "line", "#!"+program+" -u\n"), dir); err != nil || !readsSettings(program) {
			t.Errorf("%s in a first line: %v", name, err)
		}
	}
}

// besideEach lays out scripts for node, and beside each what node would run instead.
func besideEach(t *testing.T, dir string) {
	t.Helper()
	file(t, dir, "package.json", `{"type":"module"}`)
	const looked, another = "console.log('looked')\n", "console.log('another')\n"
	for name, body := range map[string]string{
		"x.js": another, "x.js\v": looked, "u\ufffd.js": another, "u\xff.js": looked, "plain.js": looked, "a b\v.js": looked, "50%25.js": looked, "50%.js": another, "q?a.js": looked, "q": another,
		"in\xff/s.js": looked, "in\ufffd/s.js": another, "deep/in/x": another, "deep/s.js": looked, "s.js": another,
	} {
		if !onDisk(name) {
			continue
		}
		folder(t, dir, filepath.Dir(name))
		file(t, dir, name, body)
	}
	links := map[string]string{"blank.js": "x.js\v", "bytes.js": "u\xff.js", "folder": "in\xff", "lnk": "deep/in", "good.js": "plain.js", "good": "deep"}
	for name, to := range links {
		if !onDisk(to) {
			continue
		}
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// onDisk: a Mac's disk has only names in UTF-8.
func onDisk(name string) bool { return runtime.GOOS != "darwin" || utf8.ValidString(name) }

// The same with the real node: beside each script lies what node would run instead.
func TestNodeRunsTheScriptThatIsLookedAt(t *testing.T) {
	node := realOne(t, "node")
	dir := wholeDir(t)
	besideEach(t, dir)
	for _, c := range []struct {
		from, word string
		clear      bool
	}{
		{"", "./plain.js", true}, {"", "./good.js", true}, {"", "good/s.js", true}, {"", "./a b\v.js", true}, {"", "./50%25.js", true}, {"", "./q?a.js", true}, {"good", "./s.js", true}, {"deep", "../plain.js", true},
		{"", "./x.js\v", false}, {"", "./blank.js", false}, {"", "./u\xff.js", false}, {"", "./bytes.js", false}, {"", "folder/s.js", false}, {"folder", "./s.js", false}, {"", "lnk/../s.js", false},
	} {
		from := filepath.Join(dir, c.from)
		if _, err := os.Stat(from + "/" + c.word); err != nil && runtime.GOOS == "darwin" {
			continue
		}
		files, err := Look(keywire.Request{Program: node, Argv: []string{"node", c.word}, Folder: from})
		files.Close()
		var unsure *UnsureStartError
		if (err == nil) != c.clear || err != nil && (!errors.As(err, &unsure) || unsure.Why != OddPath) {
			t.Errorf("%q in %q: %v, want it clear: %t", c.word, c.from, err, c.clear)
		}
		cmd := exec.CommandContext(t.Context(), node, c.word)
		cmd.Dir, cmd.Env = from, []string{"PATH=/usr/bin:/bin", "HOME=" + dir}
		if out, err := cmd.CombinedOutput(); c.clear && (err != nil || string(out) != "looked\n") {
			t.Errorf("%q in %q was accepted, and another file ran: %q, %v", c.word, c.from, out, err)
		}
	}
}

// A script for node that is a link has to lead to the same file still, not to one that has
// the same in it.
func TestALinkToAScriptStaysWhereItLeads(t *testing.T) {
	dir := wholeDir(t)
	node, perl := file(t, folder(t, dir, "bin"), "node", "fixture"), file(t, filepath.Join(dir, "bin"), "perl", "fixture")
	for _, name := range []string{"s", "t"} {
		file(t, dir, name, "#!"+node+"\none\n")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("s", link); err != nil {
		t.Fatal(err)
	}
	for _, plan := range []keywire.Request{
		{Program: node, Argv: []string{"node", "./link"}, Folder: dir},
		{Program: link, Argv: []string{"link"}, Folder: dir},
		{Program: perl, Argv: []string{"perl", "./link"}, Folder: dir},
		{Program: "/usr/bin/env", Argv: []string{"env", "./link"}, Folder: dir},
	} {
		files := looked(t, plan)
		if !files.Same() {
			t.Errorf("%q isn't the same right away", plan.Argv)
		}
		for _, to := range []string{"t", "s"} {
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(to, link); err != nil {
				t.Fatal(err)
			}
			if files.Same() != (to == "s") {
				t.Errorf("%q with the link to %s: the same: %t", plan.Argv, to, files.Same())
			}
		}
	}
}
