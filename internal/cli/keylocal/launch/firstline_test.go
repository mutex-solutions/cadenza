//go:build linux || darwin

package launch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// wholeDir is a new folder by the name the system has for it: a Mac's temporary
// folder lies behind a link.
func wholeDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// looked are the files of a plan, held until the test is over.
func looked(t *testing.T, plan keywire.Request) Files {
	t.Helper()
	files, err := Look(plan)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(files.Close)
	return files
}

// settings reports whether settings of the folder or the home are among them.
func (all Files) settings() bool {
	return slices.ContainsFunc(all, func(f File) bool { return f.Above != "" })
}

// paths are those of the files that were there, without the settings.
func (all Files) paths() []string {
	var paths []string
	for _, f := range all {
		if !f.Gone && f.Above == "" && !f.Folder {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func TestTheProgramOfAFirstLine(t *testing.T) {
	for line, want := range map[string]string{
		"/bin/sh\n": "/bin/sh ", " \t/bin/sh -e\n": "/bin/sh ", "/bin/bash -eu": "/bin/bash ", "/bin/bash -pu": "/bin/bash ", "/bin/sh -p": "", "/bin/sh -c": "", "/bin/sh -": "", "/usr/bin/awk -f": "", "/usr/bin/perl -w": "/usr/bin/perl ", "/usr/bin/env  sh": "/usr/bin/env sh", " /bin/sh": "/bin/sh ", "/bin/sh ": "/bin/sh ", "/opt/homebrew/Cellar/python@3.15/3.15.3/bin/python3.15": "/opt/homebrew/Cellar/python@3.15/3.15.3/bin/python3.15 ", "/bin/sh": "/bin/sh ", "/bin/sh\x00x\n": "", "./run\n": "", "/bin/sh " + strings.Repeat("x", 300): "",
		"/usr/bin/env sh\n": "/usr/bin/env sh", "/usr/bin/env python3.12": "/usr/bin/env python3.12", "/usr/bin/env -S node --flag 'a b'\n": "", "/usr/bin/env /opt/x\n": "",
		"/usr/bin/env -Suv run --script\n": "", "/usr/bin/env --split-string=A=1 -u B deno run\n": "",
		"\n": "", "": "", "/usr/bin/env\n": "", "/usr/bin/env -i sh\n": "", "/usr/bin/env -S PATH=/tmp sh\n": "", "/usr/bin/env -u PATH sh\n": "", "/usr/bin/env -P /tmp sh\n": "",
		"/usr/bin/env -S ${X} sh\n": "", "/usr/bin/env -S 's'h\n": "", "/usr/bin/env -S A=1\n": "", "/usr/bin/env " + strings.Repeat("x", 300): "", "/" + strings.Repeat("x", 300): "",
		"/usr/bin/env   python3 -u\n": "", "/usr/bin/env A=1 /opt/x\n": "", "/usr/bin/env env": "", "/bin/env sh": "", "/bin/sh\r\n": "", "/bin/sh -a/b": "", "/bin/sh -e -x": "",
		"/bin/$name": "", "/bin/wrapper /bin/sh": "", "/bin/../sh": "", "/usr/bin/env $name": "",
	} {
		by, name, ok := parseLine(line)
		if got := by + " " + name; ok && got != want || !ok && want != "" {
			t.Errorf("%q: %q, %t; want %q", line, got, ok, want)
		}
	}
}

// A file that a name leads to before the one that was remembered is another
// one, though nothing happened to that.
func TestAnotherFileOfTheNameIsNoticed(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	path := file(t, second, "mine", "")
	program, ok := lookAt(path, nil, always, false)
	if !ok {
		t.Fatal("not there")
	}
	defer func() { _ = program.held.Close() }()
	program.Name, program.Search = "mine", first+":"+second
	if !(Files{program}).Same() {
		t.Fatal("changed by itself")
	}
	file(t, first, "mine", "")
	if (Files{program}).Same() {
		t.Error("nobody noticed the first one")
	}
}

// What can't be found when the person would be asked can't be told from what
// lies there later: such a plan is refused.
func TestAFirstLineThatLeadsNowhereIsRefused(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	wrapper := file(t, dir, "node-99", "#!/bin/sh\n")
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(file(t, dir, "env", "fixture"), alias); err != nil {
		t.Fatal(err)
	}
	for name, line := range map[string]string{
		"linked env": alias, "attribute": "[allow(dead_code)]",
		"a program that isn't there": "/no/such/program", "a name nobody has": "/usr/bin/env no-such-program", "env without a name": "/usr/bin/env",
		"a wrapper": wrapper, "beside the program": "/usr/bin/env node-99",
		"another search": "/usr/bin/env -S PATH=/tmp sh", "itself": loop, "nothing": "", "a folder": dir,
	} {
		file(t, dir, "loop", "#!"+line+"\n")
		plan := keywire.Request{Program: loop, Argv: []string{"loop"}, Folder: dir}
		var unclear *UnclearError
		if files, err := Look(plan); !errors.As(err, &unclear) || unclear.Script != loop || files != nil {
			t.Errorf("%s: %d files, %v", name, len(files), err)
		}
	}
}

func TestFileArgumentsCountByContentsNotFirstLine(t *testing.T) {
	dir := wholeDir(t)
	reader := file(t, dir, "reader", "fixture")
	other := file(t, dir, "other", "fixture")
	for _, line := range []string{"#!/usr/bin/env -S reader --quiet", "#!" + other, "#![allow(dead_code)]"} {
		script := filepath.Join(dir, "script")
		if err := os.WriteFile(script, []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		files := looked(t, keywire.Request{Program: reader, Argv: []string{"reader", "script"}, Folder: dir})
		if !slices.Equal(files.paths(), []string{reader, script}) || files[2].Started || files[2].Sum == "" || !files.Same() {
			t.Fatalf("%q: expected only the reader and its unchanged input, got %q", line, files.paths())
		}
		file(t, dir, "script", line+"\nchanged")
		if files.Same() {
			t.Errorf("%q: missed changed input", line)
		}
	}
}

func TestInterpreterSearch(t *testing.T) {
	own := func(path string) bool { return path == "/own/tool" }
	dirs := []string{"/system"}
	system, search := searchPaths(dirs, "/own/script")
	if search != "/system:/own" {
		t.Errorf("path %s", search)
	}
	if got := lookup("tool", system, own); got != "" {
		t.Errorf("local interpreter %s", got)
	}
	if got := lookup("tool", system, func(string) bool { return true }); got != "/system/tool" {
		t.Errorf("system interpreter %s", got)
	}
}

// A run's mark is this program's word, whatever an agent adds.
func TestNobodySetsTheMark(t *testing.T) {
	a := Action{Mark: "own", Plan: keywire.Request{Program: "/bin/sh", Vars: []string{MarkName + "=other"}}}
	if env := a.environment(); env[0] != MarkName+"=own" || slices.Contains(env, MarkName+"=other") {
		t.Errorf("%q", env)
	}
}

// Each argument that is a file is remembered by what is in it, script or not:
// also where only the contents changed, and where there was no file at first.
func TestEachFileThatAProgramIsGivenIsRemembered(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, path string){
		"other contents": func(t *testing.T, path string) { t.Helper(); file(t, filepath.Dir(path), "plain", "exit 9\n") },
		"gone":           func(_ *testing.T, path string) { _ = os.Remove(path) },
		"one that wasn't there": func(t *testing.T, path string) {
			t.Helper()
			file(t, filepath.Dir(path), "later", "exit 9\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			j := newJob(t, "")
			path := file(t, j.dir, "plain", "exit 6\n")
			j.Plan.Argv, j.Plan.Folder = []string{"sh", "plain", "later"}, j.dir
			j.Files = looked(t, j.Plan)
			if !j.Files.Same() {
				t.Fatal("changed by itself")
			}
			change(t, path)
			if e := j.begin().end(); e != (Ending{-1, Changed}) {
				t.Errorf("ended %+v", e)
			}
		})
	}
}

// Times and sizes can stay as they were, so what is in a file counts by itself.
func TestTheContentsCountByThemselves(t *testing.T) {
	path := file(t, t.TempDir(), "plain", "one")
	f, ok := lookAt(path, nil, always, false)
	if !ok || f.Sum == "" {
		t.Fatalf("remembered %+v", f)
	}
	defer func() { _ = f.held.Close() }()
	f.Sum = strings.Repeat("0", len(f.Sum))
	if (Files{f}).Same() {
		t.Error("only its number, its size and its times were compared")
	}
}

// A file that is found by several paths is one file: it is read and counted
// once, so two of 200 MB are no more than may be given.
func TestAFileFoundByTwoPathsCountsOnce(t *testing.T) {
	dir := wholeDir(t)
	for _, name := range []string{"one", "two"} {
		path := file(t, dir, name, "")
		if err := os.Truncate(path, 200<<20); err != nil { // takes no room on the disk
			t.Fatal(err)
		}
	}
	files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "./one", "../" + filepath.Base(dir) + "/two"}, Folder: dir})
	if got := files.paths(); len(got) != 5 || !files.Same() {
		t.Errorf("remembered %q", got)
	}
}

// A file too large to be read doesn't count: it is compared by its number, its
// size and its times, however much else the command is given.
func TestAFileTooLargeToReadDoesNotCount(t *testing.T) {
	dir := wholeDir(t)
	for name, size := range map[string]int64{"large": mostRead + 1, "one": 200 << 20, "two": 200 << 20} {
		if err := os.Truncate(file(t, dir, name, ""), size); err != nil { // takes no room on the disk
			t.Fatal(err)
		}
	}
	files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "large", "one", "two"}, Folder: dir})
	if files[2].Sum != "" || files[3].Sum == "" || !files.Same() {
		t.Errorf("remembered %+v", files[2:4])
	}
}

func always(os.FileInfo) bool { return true }

// A file is counted and read once, by however many paths it is found.
func TestAFileOfTwoPathsIsReadOnce(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "one", "twelve bytes")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	l := looking{folder: dir}
	defer func() { l.files.Close() }()
	if err := l.arguments([]string{"one"}); err != nil {
		t.Fatal(err)
	}
	l.files[0].Sum = "read before" // shows whether that is taken, or the file read again
	if err := l.arguments([]string{"sub/../one", "./one"}); err != nil {
		t.Fatal(err)
	}
	again := slices.ContainsFunc(l.files, func(f File) bool { return f.Sum != "read before" })
	if len(l.files) < 3 || l.read != 12 || again {
		t.Errorf("read %d bytes, remembered %+v", l.read, l.files)
	}
}

// What is written to a file after it was counted isn't read, and it isn't the
// same file any more.
func TestAFileThatGrowsStaysWithinTheLimit(t *testing.T) {
	dir := t.TempDir()
	path := file(t, dir, "log", "counted")
	counted := File{}
	f, ok := lookAt(path, nil, func(info os.FileInfo) bool {
		counted.Size = info.Size()
		file(t, dir, "log", "counted, and more")
		return true
	}, false)
	if !ok {
		t.Fatal("not there")
	}
	defer f.held.Close()
	want, _ := lookAt(file(t, dir, "before", "counted"), nil, always, false)
	defer want.held.Close()
	if counted.Size != 7 || f.Size != 7 || f.Sum != want.Sum {
		t.Errorf("counted %d bytes, read others: %+v", counted.Size, f)
	}
	if f.same() {
		t.Error("nobody noticed what was added")
	}
}

// Settings of the folder are remembered for programs that read them.
func TestTheSettingsOfTheFolderAreRemembered(t *testing.T) {
	for _, name := range []string{".git/config", ".npmrc", "package.json"} {
		for _, there := range []bool{false, true} {
			top := t.TempDir()
			below := filepath.Join(top, "a", "b")
			for _, dir := range []string{below, filepath.Join(top, ".git"), filepath.Join(top, "a", ".git")} {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if there {
				file(t, top, name, "one")
			}
			reads := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: below})
			other := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat"}, Folder: below})
			if !reads.settings() || other.settings() || !reads.Same() || !other.Same() {
				t.Fatalf("%s: read by sh %t, by cat %t", name, reads.settings(), other.settings())
			}
			file(t, filepath.Join(top, "a"), name, "two")
			if reads.Same() || !other.Same() {
				t.Errorf("%s, there before: %t: the same for sh %t, for cat %t", name, there, reads.Same(), other.Same())
			}
		}
	}
}

func TestWhoReadsSettings(t *testing.T) {
	for name, want := range map[string]bool{"git": true, "python3.12": true, "node-22": true, "psql": true, "curl": true, "svn": true, "hg": true, "svnadmin": false, "cat": false, "gitleaks": false, "true": false, "shasum": false} {
		if readsSettings("/no/such/"+name) != want {
			t.Errorf("%s: %t", name, !want)
		}
	}
	// A script does, whatever it is called.
	if files := looked(t, keywire.Request{Program: file(t, t.TempDir(), "deploy", "#!/bin/sh\n"), Argv: []string{"deploy"}, Folder: "/"}); !files.settings() {
		t.Error("a script reads none")
	}
}

func TestRunnableFileArgument(t *testing.T) {
	dir := wholeDir(t)
	reader := file(t, dir, "reader", "fixture")
	tool := file(t, dir, "tool", "fixture")
	script := file(t, dir, "input", "#!"+tool+"\n")
	plan := keywire.Request{Program: reader, Folder: dir, Argv: []string{"reader", "input"}}
	files := looked(t, plan)
	if !slices.Equal(files.paths(), []string{reader, script, tool}) || !files.Same() {
		t.Errorf("remembered %q", files.paths())
	}
	file(t, dir, "tool", "changed")
	if files.Same() {
		t.Error("missed changed interpreter")
	}
	file(t, dir, "input", "#!relative\n") // whether that is ever run, nobody can say
	files = looked(t, plan)
	if file(t, dir, "input", "#!other\n"); files.Same() {
		t.Error("missed changed input")
	}
}

func TestEachRunnableArgumentHasItsOwnInterpreter(t *testing.T) {
	dir := wholeDir(t)
	one := file(t, dir, "one", "fixture")
	two := file(t, dir, "two", "fixture")
	first := file(t, dir, "first", "#!"+one+"\n")
	second := file(t, dir, "second", "#!"+two+"\n")
	// Sparse files exercise first-line reading independently of content sums.
	want := []string{first, one, second, two}
	for _, path := range want {
		if err := os.Truncate(path, mostRead+1); err != nil {
			t.Fatal(err)
		}
	}
	l := looking{folder: dir}
	defer func() { l.files.Close() }()
	if err := l.arguments([]string{"first", "second"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(l.files.paths(), want) {
		t.Errorf("remembered %q, want %q", l.files.paths(), want)
	}
}

func TestUnreadablePrograms(t *testing.T) {
	dir := t.TempDir()
	reader := file(t, dir, "reader", "fixture")
	other := file(t, dir, "other", "fixture")
	if err := os.Chmod(other, 0o100); err != nil { //nolint:gosec // execute-only fixture, never started
		t.Fatal(err)
	}
	if f, err := os.Open(other); err == nil {
		f.Close()
		t.Skip("this user can read execute-only files")
	}
	for _, plan := range []keywire.Request{{Program: other}, {Program: "/bin/sh", Argv: []string{"sh", other}}, {Program: file(t, dir, "script", "#!"+other+"\n")}} {
		plan.Folder = dir
		files, err := Look(plan)
		files.Close()
		if err == nil {
			t.Errorf("accepted %q %q", plan.Program, plan.Argv)
		}
	}
	files := looked(t, keywire.Request{Program: reader, Argv: []string{"reader", other}, Folder: dir}) // only given to it
	if !files.Same() || !slices.Contains(files.paths(), other) {
		t.Errorf("remembered %q", files.paths())
	}
	if err := os.Chmod(other, 0o700); err != nil { //nolint:gosec // so that it can be written
		t.Fatal(err)
	}
	if file(t, dir, "other", "changed"); files.Same() {
		t.Error("nobody noticed another one")
	}
}

func TestInterpreterBesideProgram(t *testing.T) {
	dir := t.TempDir()
	file(t, dir, "node-99", "fixture")
	path := file(t, dir, "script", "#!/usr/bin/env node-99\n")
	files := looked(t, keywire.Request{Program: path, Folder: dir})
	if !files.Same() || !slices.Contains(files.paths(), dir+"/node-99") {
		t.Errorf("remembered %q", files.paths())
	}
	if file(t, dir, "node-99", "another"); files.Same() {
		t.Error("nobody noticed another interpreter")
	}
}
