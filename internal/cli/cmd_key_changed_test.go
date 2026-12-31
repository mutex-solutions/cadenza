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
		"a file that wasn't there":           {nil, []string{"/bin/sh", "later"}, map[string]string{"later": "exit 9\n"}, 3},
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
	for word, argv := range map[string][]string{"-C": {"-C", "/", "/bin/sh"}, "PATH=/tmp": {"PATH=/tmp", "sh"}, "-S": {"-S", "sh x"}} {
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
