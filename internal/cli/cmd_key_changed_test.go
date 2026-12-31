//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What the first command starts is what was there when the person was asked:
// also what env finds for a script, and any file it is given.
func TestKeyRunsWhatThePersonWasAskedAbout(t *testing.T) {
	const other = "#!/bin/sh\nexit 9\n"
	for name, c := range map[string]struct {
		files  map[string]string
		argv   []string // of files in the folder, or a program of the system's
		change map[string]string
		code   int
	}{
		"sh laid beside a script":            {map[string]string{"tool": "#!/usr/bin/env sh\nexit 6\n"}, []string{"./tool"}, map[string]string{"sh": other}, 6},
		"sh laid beside a script it's given": {map[string]string{"tool": "#!/usr/bin/env sh\nexit 6\n"}, []string{"/bin/sh", "./tool"}, map[string]string{"sh": other}, 6},
		"a file without a first line":        {map[string]string{"plain": "exit 6\n"}, []string{"/bin/sh", "plain"}, map[string]string{"plain": "exit 9\n"}, 3},
		"a file that wasn't there":           {nil, []string{"/bin/sh", "-c", "exit 6", "later"}, map[string]string{"later": "exit 9\n"}, 3},
		"settings of the folder":             {map[string]string{"package.json": "{}"}, []string{"/bin/sh", "-c", "exit 6"}, map[string]string{"package.json": "{ }"}, 3},
		"a file written again, the same":     {map[string]string{"plain": "exit 6\n"}, []string{"/bin/sh", "plain"}, map[string]string{"plain": "exit 6\n"}, 6},
		"a program written again, the same":  {map[string]string{"tool": "#!/bin/sh\nexit 6\n"}, []string{"./tool"}, map[string]string{"tool": "#!/bin/sh\nexit 6\n"}, 6},
		"settings written again, the same":   {map[string]string{"package.json": "{}"}, []string{"/bin/sh", "-c", "exit 6"}, map[string]string{"package.json": "{}"}, 6},
	} {
		t.Run(name, func(t *testing.T) {
			f, run, _ := newKeyRunner(t)
			dir := t.TempDir()
			t.Chdir(dir)
			put := func(files map[string]string) {
				for name, text := range files {
					// By another name first: a program that runs can't be written.
					must(t, os.WriteFile(filepath.Join(dir, "new"), []byte(text), 0o700)) //nolint:gosec // a program in the test's own folder
					must(t, os.Rename(filepath.Join(dir, "new"), filepath.Join(dir, name)))
				}
			}
			put(c.files)
			f.asked = func() { put(c.change) }
			got := run(c.code, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, c.argv)...)
			f.Lock()
			defer f.Unlock()
			if refused := c.code == 3; refused != strings.Contains(got, "no key: changed.") || refused != (len(f.starts) == 0) {
				t.Errorf("%q, %d starts", got, len(f.starts))
			}
		})
	}
}

// Links on the way are followed before "..", as the system does it: for a file
// the program is given, and for the folder it runs in.
func TestKeyFollowsLinksAsTheSystemDoes(t *testing.T) {
	put := func(text string, path ...string) string {
		name := filepath.Join(path...)
		must(t, os.MkdirAll(filepath.Dir(name), 0o700))
		must(t, os.WriteFile(name, []byte(text), 0o600))
		return name
	}
	for name, lay := range map[string]func(dir string) (folder, changed string, argv []string){
		"a file behind a link": func(dir string) (string, string, []string) {
			must(t, os.MkdirAll(filepath.Join(dir, "other", "in"), 0o700))
			must(t, os.Symlink("other/in", filepath.Join(dir, "sub")))
			return dir, put("exit 6\n", dir, "other", "x"), []string{"/bin/sh", "sub/../x"}
		},
		"a file behind a whole path with a link": func(dir string) (string, string, []string) {
			must(t, os.MkdirAll(filepath.Join(dir, "other", "in"), 0o700))
			must(t, os.Symlink("other/in", filepath.Join(dir, "sub")))
			return dir, put("exit 6\n", dir, "other", "x"), []string{"/bin/sh", dir + "/sub/../x"}
		},
		"a file above a folder that is a link": func(dir string) (string, string, []string) {
			must(t, os.MkdirAll(filepath.Join(dir, "other", "in"), 0o700))
			must(t, os.Symlink("other/in", filepath.Join(dir, "sub")))
			return filepath.Join(dir, "sub"), put("exit 6\n", dir, "other", "x"), []string{"/bin/sh", "../x"}
		},
		"settings above a folder that is a link": func(dir string) (string, string, []string) {
			must(t, os.MkdirAll(filepath.Join(dir, "other", "in"), 0o700))
			must(t, os.Symlink("other/in", filepath.Join(dir, "sub")))
			return filepath.Join(dir, "sub"), put("{}", dir, "other", "package.json"), []string{"/bin/sh", "-c", "exit 6"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, run, _ := newKeyRunner(t)
			folder, changed, argv := lay(t.TempDir())
			t.Chdir(folder)
			f.env = []string{"PWD=" + folder}
			ask := slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, argv)
			run(6, ask...)
			f.Lock()
			if f.plan.Folder != folder {
				t.Errorf("the card shows the folder %q, want %q", f.plan.Folder, folder)
			}
			f.asked = func() { put("exit 9\n", changed) }
			f.Unlock()
			got := run(3, ask...)
			f.Lock()
			defer f.Unlock()
			if !strings.Contains(got, "no key: changed.") || len(f.starts) != 1 {
				t.Errorf("%q, %d starts", got, len(f.starts))
			}
		})
	}
}

// A program may tidy the path it is given before it opens it: then the name
// before a ".." goes without being followed, and a "/" at the end goes too. sh
// stands for such a program here, and the file it opens that way is remembered.
func TestKeyRemembersThePathAsAProgramTidiesIt(t *testing.T) {
	put := func(text string, path ...string) {
		name := filepath.Join(path...)
		must(t, os.MkdirAll(filepath.Dir(name), 0o700))
		must(t, os.WriteFile(name, []byte(text), 0o600))
	}
	for name, c := range map[string]struct {
		folder  string // in the test's own, and the link "work" leads to "real/project"
		arg     string // "DIR" is the test's folder
		tidy    string // how the program gets from $1, or from the folder in $2, to the file it opens
		changed string // that file
		before  int    // what it ends with while nothing has changed; -1: it isn't there yet
	}{
		"from the folder as it is written":                {"real/project", "sub/../x", `./${1#sub/../}`, "real/project/x", 6},
		"a whole path":                                    {"real/project", "DIR/real/project/sub/../x", `${1%/sub/../x}/x`, "real/project/x", 6},
		"from the folder as the system calls it":          {"work", "../sub/../x", `$(pwd -P)/../x`, "real/x", 6},
		"from the folder as it is written, behind a link": {"work", "../x", `${2%/*}/x`, "x", 6},
		"a file that wasn't there, with a slash behind":   {"real/project", "later/", `${1%/}`, "real/project/later", -1},
	} {
		t.Run(name, func(t *testing.T) {
			f, run, _ := newKeyRunner(t)
			dir, err := filepath.EvalSymlinks(t.TempDir())
			must(t, err)
			for _, in := range []string{"real", "real/project"} {
				must(t, os.MkdirAll(filepath.Join(dir, in, "other", "in"), 0o700))
				must(t, os.Symlink("other/in", filepath.Join(dir, in, "sub")))
				put("exit 5\n", dir, in, "other", "x") // where the system gets to
			}
			must(t, os.Symlink("real/project", filepath.Join(dir, "work")))
			folder := filepath.Join(dir, c.folder)
			t.Chdir(folder)
			f.env = []string{"PWD=" + folder}
			ask := []string{"use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", `exec /bin/sh "` + c.tidy + `"`, "sh", strings.Replace(c.arg, "DIR", dir, 1), folder}
			if c.before >= 0 {
				put("exit 6\n", dir, c.changed)
				run(c.before, ask...)
			}
			f.Lock()
			f.asked = func() { put("exit 9\n", dir, c.changed) }
			f.Unlock()
			got := run(3, ask...)
			f.Lock()
			defer f.Unlock()
			if !strings.Contains(got, "no key: changed.") || len(f.starts) > 1 {
				t.Errorf("%q, %d starts", got, len(f.starts))
			}
		})
	}
}

// A script of which nobody can say what would run it is refused before the
// person is asked, and the agent hears which one.
func TestKeyAsksNothingForAnUnclearScript(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "tool")
	for _, line := range []string{"#!/no/such/program", "#!/usr/bin/env no-such-program", "#!/usr/bin/env -S PATH=/tmp sh"} {
		must(t, os.WriteFile(script, []byte(line+"\nexit 6\n"), 0o700)) //nolint:gosec // a program in the test's own folder
		got := run(3, "use", "TOKEN", "--why", "read", "--", script)
		if !strings.Contains(got, "no key: unclear.") || !strings.Contains(got, script) {
			t.Errorf("%s: %q", line, got)
		}
	}
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" {
		t.Error("somebody was asked")
	}
}

// The script on the card is what runs. Where its first line has an option with
// which something else might, nobody is asked, and nothing runs.
func TestKeyRunsTheScriptItselfOrNothing(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "dir tool", "run")
	must(t, os.Mkdir(filepath.Dir(script), 0o700))
	must(t, os.WriteFile(filepath.Join(dir, "dir"), []byte("#!/bin/sh\necho other\nexit 23\n"), 0o700)) //nolint:gosec // a stand-in in the test's own folder
	for option, code := range map[string]int{"": 24, " -e": 24, " -eu": 24, " -c": 3, " -ec": 3, " -s": 3, " --": 3} {
		must(t, os.WriteFile(script, []byte("#!/bin/sh"+option+"\necho looked\nexit 24\n"), 0o700)) //nolint:gosec // a program in the test's own folder
		got := run(code, "use", "TOKEN", "--why", "read", "--", script)
		f.Lock()
		if asked := f.plan.Program == script; asked != (code == 24) || strings.Contains(got, "other") || asked != strings.Contains(got, "looked") {
			t.Errorf("sh%s: the card shows %q, and it says %q", option, f.plan.Program, got)
		}
		f.plan = w.Request{}
		f.Unlock()
	}
}

// The agent hears what to do instead, and that works: the person sees the
// interpreter and the script, and the script runs.
func TestKeyWorksWhereTheInterpreterIsNamed(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.env = []string{"PATH=/usr/bin:/bin"} // where the word sh is looked for
	script := filepath.Join(t.TempDir(), "a tool")
	for line, advice := range map[string]string{
		"#!/bin/sh -c":                  "Name the interpreter yourself: sh SCRIPT.",
		"#!/usr/bin/env -S bash -c":     "Name the interpreter yourself: bash SCRIPT.",
		"#!/no/such/python3 -m":         "Name the interpreter yourself: python3 SCRIPT.",
		"#!/usr/bin/awk -f":             "Name the interpreter yourself: awk -f SCRIPT.",
		"#!/usr/bin/make":               "Name the interpreter yourself: make -f SCRIPT.",
		"#!/usr/bin/sed -nf":            "Name the interpreter yourself: sed -nf SCRIPT.",
		"#!/usr/bin/sed -n -E -f":       "Name the interpreter yourself: sed -n -E -f SCRIPT.",
		"#!/usr/bin/env -S gawk -bf":    "Name the interpreter yourself: gawk -bf SCRIPT.",
		"#!/usr/bin/sed -n":             "Name the interpreter yourself: INTERPRETER SCRIPT.",
		"#!/usr/bin/awk -F: -f":         "Name the interpreter yourself: INTERPRETER SCRIPT.",
		"#!/usr/bin/sed --posix -f":     "Name the interpreter yourself: INTERPRETER SCRIPT.",
		"#!/usr/bin/expect":             "Name the interpreter yourself: expect SCRIPT.",
		"#!/usr/bin/env no-such":        "Name the interpreter yourself: INTERPRETER SCRIPT.",
		"#!/usr/bin/nice":               "Name the interpreter yourself: INTERPRETER SCRIPT.",
		"#!/bin/sh -c \x1b[2J and more": "Name the interpreter yourself: sh SCRIPT.",
	} {
		must(t, os.WriteFile(script, []byte(line+"\nexit 6\n"), 0o700)) //nolint:gosec // a program in the test's own folder
		if got := run(3, "use", "TOKEN", "--why", "read", "--", script); !strings.Contains(got, advice) || strings.Contains(got, "\x1b") {
			t.Errorf("%s: %q", line, got)
		}
		f.Lock()
		if f.plan.ID != "" {
			t.Errorf("%s: somebody was asked", line)
		}
		f.Unlock()
		run(6, "use", "TOKEN", "--why", "read", "--", "sh", script)
		f.Lock()
		if !slices.Equal(f.plan.Argv, []string{"sh", script}) {
			t.Errorf("%s: the card shows %q", line, f.plan.Argv)
		}
		f.plan = w.Request{}
		f.Unlock()
	}
}

// The advice for a script of sed prints what the script itself would: with -n only
// the lines that it names.
func TestKeyAdviceKeepsTheOptionsOfAFirstLine(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.env = []string{"PATH=/usr/bin:/bin"} // where the word sed is looked for
	dir := t.TempDir()
	script, text := filepath.Join(dir, "tool"), filepath.Join(dir, "text")
	must(t, os.WriteFile(text, []byte("line one\nline two\n"), 0o600))
	for first, argv := range map[string][]string{"#!/usr/bin/sed -nf": {"sed", "-nf"}, "#!/usr/bin/sed -n -f": {"sed", "-n", "-f"}} {
		must(t, os.WriteFile(script, []byte(first+"\n/two/p\n"), 0o700)) //nolint:gosec // a program in the test's own folder
		if got := run(3, "use", "TOKEN", "--why", "read", "--", script, text); !strings.Contains(got, "yourself: "+strings.Join(argv, " ")+" SCRIPT.") {
			t.Errorf("%s: %q", first, got)
		}
		got := run(0, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, argv, []string{script, text})...)
		if !strings.Contains(got, "line two") || strings.Contains(got, "line one") || strings.Count(got, "line two") != 1 {
			t.Errorf("%q: %q", argv, got)
		}
	}
}

// An option of an interpreter that isn't known is named, and nobody is asked.
func TestKeyNamesTheOptionItDoesNotKnow(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	script := filepath.Join(t.TempDir(), "tool")
	must(t, os.WriteFile(script, []byte("exit 6\n"), 0o600))
	got := run(3, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "--such", script)
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" || !strings.Contains(got, "With --such after ") || !strings.Contains(got, "script of its own") {
		t.Errorf("asked %q, %q", f.plan.ID, got)
	}
}

// The files a command is given are read before the person is asked. How much of
// them is counted, all together: more is refused, and the agent hears what to do.
func TestKeyAsksNothingForTooMuchToRead(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	var files []string
	for _, name := range []string{"one", "two", "three"} {
		path := filepath.Join(dir, name)
		must(t, os.WriteFile(path, nil, 0o600))
		must(t, os.Truncate(path, 200<<20)) // takes no room on the disk
		files = append(files, path)
	}
	use := []string{"use", "TOKEN", "--why", "read", "--", emptyProgram}
	run(0, append(use, files[0], files[1], files[0])...)
	f.Lock()
	f.plan = w.Request{}
	f.Unlock()
	got := run(3, append(use, files...)...)
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" || !strings.Contains(got, "no key: too_large.") || !strings.Contains(got, "512 MB") || !strings.Contains(got, "fewer or smaller files") {
		t.Errorf("asked %q, %q", f.plan.ID, got)
	}
}

// Where a word could change what starts, or where, the agent hears which one and
// what works instead.
func TestKeyAsksNothingForAnUnsureStart(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	for word, argv := range map[string][]string{"-C": {"-C", "/", "/bin/sh"}, "-S": {"-S", "sh x"}} {
		got := run(3, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--", "/usr/bin/env"}, argv)...)
		if !strings.Contains(got, "no key: unclear. With "+word+" ") || !strings.Contains(got, "env NAME=VALUE PROGRAM") {
			t.Errorf("%s: %q", word, got)
		}
	}
	for _, name := range []string{"sudo", "busybox"} {
		through := filepath.Join(t.TempDir(), name) // a stand-in
		must(t, os.Symlink(emptyProgram, through))
		if got := run(3, "use", "TOKEN", "--why", "read", "--", through, "/bin/sh"); !strings.Contains(got, "Start the program itself: a key can't be used through "+name+".") {
			t.Errorf("%s: %q", name, got)
		}
	}
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" {
		t.Error("somebody was asked")
	}
}

// Where there is no folder when the helper looks, nobody is asked, though there
// may be one again before anything starts.
func TestKeyAsksNothingWithoutItsFolder(t *testing.T) {
	for name, instead := range map[string]func(path string) error{
		"gone":   func(string) error { return nil },
		"a file": func(path string) error { return os.WriteFile(path, nil, 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			f, run, _ := newKeyRunner(t)
			work := filepath.Join(t.TempDir(), "work")
			must(t, os.Mkdir(work, 0o700))
			t.Chdir(work)
			f.Lock()
			f.env = []string{"PWD=" + work}
			f.called = func() { // the caller knows its folder by now, the helper hasn't looked
				f.called = nil
				must(t, os.Remove(work))
				must(t, instead(work))
			}
			f.asked = func() {
				_ = os.Remove(work)
				must(t, os.Mkdir(work, 0o700))
			}
			f.Unlock()
			got := run(3, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", "echo ran")
			f.Lock()
			defer f.Unlock()
			if !strings.Contains(got, "The folder "+work+" isn't there") || f.plan.ID != "" || len(f.starts) != 0 {
				t.Errorf("%q, asked: %t, %d starts", got, f.plan.ID != "", len(f.starts))
			}
		})
	}
}

// Another folder at the place of the one on the card has other files.
func TestKeyDoesNotStartInAReplacedFolder(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	top := t.TempDir()
	work := filepath.Join(top, "work")
	must(t, os.Mkdir(work, 0o700))
	t.Chdir(work)
	f.asked = func() {
		must(t, os.Rename(work, filepath.Join(top, "old")))
		must(t, os.Mkdir(work, 0o700))
	}
	if got := run(3, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", "exit 6"); !strings.Contains(got, "no key: changed.") {
		t.Errorf("%q", got)
	}
}

// /dev/stdin is another file in the helper than in the program.
func TestKeyProgramMayReadItsStream(t *testing.T) {
	in, err := os.CreateTemp(t.TempDir(), "input")
	must(t, err)
	defer in.Close()
	_, err = in.WriteString("from-the-stream\n")
	must(t, err)
	_, err = in.Seek(0, 0)
	must(t, err)
	_, run, _ := keyRunnerWithInput(t, in)
	if got := run(0, "use", "TOKEN", "--input", "--why", "read", "--", "/bin/cat", "/dev/stdin"); !strings.Contains(got, "from-the-stream") {
		t.Errorf("%q", got)
	}
}

func TestKeyWithExplicitInterpreter(t *testing.T) {
	dir := t.TempDir()
	reader := filepath.Join(dir, "reader")
	must(t, os.WriteFile(reader, []byte("fixture"), 0o700)) //nolint:gosec // LookPath requires an executable file
	must(t, os.WriteFile(filepath.Join(dir, "script"), []byte("#!/usr/bin/env -S reader --quiet\n"), 0o600))
	run := func(plan w.Request) {
		files, err := launch.Look(plan)
		must(t, err)
		defer files.Close()
		if plan.Program != reader || !slices.Equal(plan.Argv, []string{reader, "script"}) || !files.Same() {
			t.Errorf("unexpected command: %q %q", plan.Program, plan.Argv)
		}
	}
	k, ok := parseKey([]string{"use", "JOB", "--why", "read", "--", reader, "script"}, dir)
	if !ok {
		t.Fatal("refused an explicit interpreter")
	}
	run(k.Plan)
}
