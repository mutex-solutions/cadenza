//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func folder(t *testing.T, path ...string) string {
	t.Helper()
	dir := filepath.Join(path...)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A path counts in every spelling in which a program takes one.
func TestAFileCountsHoweverAnArgumentNamesIt(t *testing.T) {
	for name, c := range map[string]struct {
		changed string
		argv    []string
		vars    []string
	}{
		"alone":                    {changed: "b.mk", argv: []string{"b.mk"}},
		"after a long option":      {changed: "b.mk", argv: []string{"--file=b.mk"}},
		"in a short option":        {changed: "b.mk", argv: []string{"-fb.mk"}},
		"behind short options":     {changed: "b.mk", argv: []string{"-snfb.mk"}},
		"with a sign":              {changed: "body", argv: []string{"-d", "@body"}},
		"with a sign in an option": {changed: "body", argv: []string{"--data=@body"}},
		"in a form":                {changed: "body", argv: []string{"-F", "a=@body;type=text/plain"}},
		"in a line of a shell":     {changed: "s.sh", argv: []string{"-c", ". ./s.sh && echo done"}},
		"with a space":             {changed: "my file", argv: []string{"--file=my file"}},
		"in a list":                {changed: "two", argv: []string{"-I", "one:two"}},
		"without its ending":       {changed: "deploy.js", argv: []string{"deploy"}},
		"after an option, without": {changed: "deploy.js", argv: []string{"--require=./deploy"}},
		"a folder of node":         {changed: "app/index.js", argv: []string{"app"}},
		"a folder of python":       {changed: "app/__main__.py", argv: []string{"-m", "app"}},
		"a module":                 {changed: "app/run.py", argv: []string{"-m", "app.run"}},
		"in a variable":            {changed: "cluster", vars: []string{"KUBECONFIG=./cluster"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, t.TempDir())
			folder(t, dir, "app")
			file(t, dir, "other", "one")
			file(t, dir, c.changed, "one")
			program := file(t, folder(t, dir, "bin"), "tool", "fixture")
			files := looked(t, keywire.Request{Program: program, Argv: append([]string{"tool"}, c.argv...), Vars: c.vars, Folder: dir})
			file(t, dir, "other", "two")
			if !files.Same() {
				t.Fatal("changed by itself")
			}
			file(t, dir, c.changed, "two")
			if files.Same() {
				t.Errorf("nobody noticed %s in %q", c.changed, c.argv)
			}
		})
	}
}

// Where an option names a file that isn't there, there must be none later.
func TestAFileThatAnOptionNamesMustNotComeLater(t *testing.T) {
	for _, arg := range []string{"later", "--file=later", "-flater", "@later"} {
		dir := t.TempDir()
		files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", arg}, Folder: dir})
		file(t, dir, "later", "")
		if files.Same() {
			t.Errorf("%s: nobody noticed", arg)
		}
	}
}

// The folder of the program is searched too, for one that it is told to start.
func TestAProgramBesideTheFirstOneCounts(t *testing.T) {
	bin := t.TempDir()
	program := file(t, bin, "wrapper", "fixture")
	file(t, bin, "deploy", "one")
	files := looked(t, keywire.Request{Program: program, Argv: []string{"wrapper", "deploy"}, Folder: t.TempDir()})
	file(t, bin, "deploy", "two")
	if files.Same() {
		t.Error("nobody noticed")
	}
}

// A program that only passes a command on doesn't hide that git runs.
func TestAnyWordMayNameWhoReadsSettings(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want bool
	}{
		{[]string{"cat", "60", "git", "push"}, true},
		{[]string{"cat", "-n", "5", "/usr/bin/git", "push"}, true},
		{[]string{"cat", "git push"}, true},
		{[]string{"cat", "--rsh=ssh"}, true},
		{[]string{"cat", "./own", "push"}, true}, // a link to git
		{[]string{"cat", "-lR", "digits", ".git"}, false},
	} {
		dir := t.TempDir()
		config := file(t, folder(t, dir, ".git"), "config", "one")
		if err := os.Symlink(file(t, folder(t, dir, "bin"), "git", "fixture"), filepath.Join(dir, "own")); err != nil {
			t.Fatal(err)
		}
		files := looked(t, keywire.Request{Program: "/bin/cat", Argv: c.argv, Folder: dir})
		file(t, filepath.Dir(config), "config", "two")
		if files.Settings() != c.want || files.Same() == c.want {
			t.Errorf("%q: settings %t, the same %t", c.argv, files.Settings(), files.Same())
		}
	}
}

// In a worktree of git, and in a submodule, .git is a file. The settings lie
// where it leads to.
func TestSettingsOfAWorktreeAreFollowed(t *testing.T) {
	lay := func(t *testing.T) (top, tree string) {
		t.Helper()
		top = t.TempDir()
		own := folder(t, top, "main", ".git", "worktrees", "wt")
		file(t, filepath.Join(top, "main", ".git"), "config", "one")
		file(t, own, "commondir", "../..\n")
		tree = folder(t, top, "wt")
		file(t, tree, ".git", "gitdir: "+own+"\n")
		return top, folder(t, tree, "below")
	}
	for name, change := range map[string]func(t *testing.T, top string){
		"the common settings": func(t *testing.T, top string) { t.Helper(); file(t, top, "main/.git/config", "two") },
		"its own settings": func(t *testing.T, top string) {
			t.Helper()
			file(t, top, "main/.git/worktrees/wt/config.worktree", "two")
		},
		"where they are": func(t *testing.T, top string) {
			t.Helper()
			file(t, top, "main/.git/worktrees/wt/commondir", "elsewhere\n")
		},
		"another place": func(t *testing.T, top string) { t.Helper(); file(t, top, "wt/.git", "gitdir: elsewhere\n") },
	} {
		t.Run(name, func(t *testing.T) {
			top, tree := lay(t)
			files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: tree})
			if !files.Same() {
				t.Fatal("changed by itself")
			}
			if change(t, top); files.Same() {
				t.Error("nobody noticed")
			}
		})
	}
	t.Run("a submodule", func(t *testing.T) {
		top := t.TempDir()
		config := file(t, folder(t, top, ".git", "modules", "part"), "config", "one")
		file(t, folder(t, top, "part"), ".git", "gitdir: ../.git/modules/part\n")
		files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: filepath.Join(top, "part")})
		if file(t, filepath.Dir(config), "config", "two"); files.Same() {
			t.Error("nobody noticed")
		}
	})
}

// A ".." behind a link leads where the system follows it, also for the folder
// of the program that is searched.
func TestTheFolderOfAProgramIsNotTidied(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(folder(t, dir, "other", "in"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	program := file(t, filepath.Join(dir, "other"), "tool", "fixture")
	path := dir + "/link/../tool"
	found := lookup("tool", SearchPath(path), runs)
	a, _ := os.Stat(program)
	if b, err := os.Stat(found); err != nil || !os.SameFile(a, b) {
		t.Errorf("found %q in %q", found, SearchPath(path))
	}
}

// A program may have put another variable of that name before its own.
func TestTheMarkIsFoundBehindAnother(t *testing.T) {
	env := []byte("tool\x00CADENZA_RUN=other\x00PATH=/bin\x00CADENZA_RUN=own.run\x00")
	if !hasMark(env, "own.") || hasMark(env, "third") || hasMark(env, "") || hasMark(env, "wn.run") {
		t.Error("the wrong mark")
	}
}
