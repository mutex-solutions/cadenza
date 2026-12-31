//go:build linux || darwin

package launch

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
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
		"quoted, with a space":     {changed: "my file", argv: []string{"-c", `sh "./my file" -x`}},
		"in single quotes":         {changed: "my file", argv: []string{"-c", "sh './my file'"}},
		"with a sign before":       {changed: "my file", argv: []string{"-c", `sh ./my\ file`}},
		"from the folder":          {changed: "s.sh", argv: []string{"-c", `. "$PWD/s.sh"; . ${PWD}/s.sh`}},
		"an alias of git":          {changed: "s.sh", argv: []string{"-c", "alias.x=!./s.sh"}},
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

// Such a file must not come later either.
func TestAProgramBesideTheFirstOneMustNotComeLater(t *testing.T) {
	for _, argv := range [][]string{{"wrapper", "deploy"}, {"wrapper", "-c", "deploy now"}} {
		bin := t.TempDir()
		files := looked(t, keywire.Request{Program: file(t, bin, "wrapper", "fixture"), Argv: argv, Folder: t.TempDir()})
		if file(t, bin, "deploy", ""); files.Same() {
			t.Errorf("%q: nobody noticed", argv)
		}
	}
}

// The streams of a process are others for each.
func TestStreamsAreNotCompared(t *testing.T) {
	files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "/dev/stdin", "/dev/fd/3", "--file=/dev/fd/0", "/proc/self/fd/0", "@/dev/stdin"}, Folder: "/"})
	for _, f := range files {
		if strings.HasPrefix(f.Path, "/dev/") || strings.HasPrefix(f.Path, "/proc/") {
			t.Errorf("remembered %s", f.Path)
		}
	}
}

// Another folder at the place of the one that the card showed is another one.
func TestAReplacedFolderIsNoticed(t *testing.T) {
	top := t.TempDir()
	work := folder(t, top, "work")
	link := filepath.Join(top, "link")
	if err := os.Symlink("work", link); err != nil {
		t.Fatal(err)
	}
	straight := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat"}, Folder: work})
	linked := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat"}, Folder: link})
	file(t, work, "new", "") // what is in it may change
	if !straight.Same() || !linked.Same() {
		t.Fatal("changed by itself")
	}
	if err := os.Rename(work, filepath.Join(top, "old")); err != nil {
		t.Fatal(err)
	}
	if straight.Same() {
		t.Error("nobody noticed that it is gone")
	}
	if folder(t, top, "work"); straight.Same() || linked.Same() {
		t.Error("nobody noticed another folder")
	}
}

// Which folder it is has to be known, or there is nothing to compare: one that
// isn't there, or is no folder, is refused.
func TestAFolderThatIsNotThereIsRefused(t *testing.T) {
	dir := t.TempDir()
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink("nothing", dangling); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{filepath.Join(dir, "gone"), file(t, dir, "plain", ""), dangling, filepath.Join(dir, "plain", "in"), ""} {
		files, err := Look(keywire.Request{Program: "/bin/cat", Argv: []string{"cat"}, Folder: folder})
		files.Close()
		var none *NoFolderError
		if !errors.As(err, &none) || none.Folder != folder {
			t.Errorf("%q: %v", folder, err)
		}
	}
}

// A command that was looked at starts in the folder that is held since then, and
// never by its path instead.
func TestNothingStartsWithoutTheFolderThatWasLookedAt(t *testing.T) {
	for name, lose := range map[string]func(Files) Files{
		"not remembered": func(all Files) Files { return slices.DeleteFunc(all, func(f File) bool { return f.Folder }) },
		"not held": func(all Files) Files {
			for i := range all {
				if all[i].Folder {
					all[i].held = nil
				}
			}
			return all
		},
	} {
		j := newJob(t, `echo ran > "$1/ran"`)
		j.Plan.Folder = j.dir
		j.Files = lose(slices.Clone(looked(t, j.Plan)))
		if e := j.begin().end(); e != (Ending{-1, Changed}) || regular(j.dir+"/ran") {
			t.Errorf("%s: ended %+v, ran: %t", name, e, regular(j.dir+"/ran"))
		}
	}
}

// Git starts a hook by its name, also where nobody may list them. What they are
// can't be compared then, so such a folder is refused.
func TestHooksThatCannotBeListedAreRefused(t *testing.T) {
	dir := wholeDir(t)
	hooks := folder(t, dir, ".git", "hooks")
	file(t, filepath.Dir(hooks), "config", "")
	file(t, hooks, "pre-commit", "#!/bin/sh\n")
	plan := keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: dir}
	before := looked(t, plan)
	if err := os.Chmod(hooks, 0o300); err != nil { //nolint:gosec // a folder of the test that nobody can list
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(hooks, 0o700) }) //nolint:gosec // so that it can be removed
	if _, err := os.ReadDir(hooks); err == nil {
		t.Skip("this user can list every folder")
	}
	files, err := Look(plan)
	files.Close()
	var unclear *UnclearError
	if !errors.As(err, &unclear) || !unclear.Shut || unclear.Script != hooks || before.Same() {
		t.Errorf("%v, the same as before: %t", err, before.Same())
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
		if files.settings() != c.want || files.Same() == c.want {
			t.Errorf("%q: settings %t, the same %t", c.argv, files.settings(), files.Same())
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

// These name programs to start, or are started themselves. git looks for its
// hooks in the folder that all worktrees share.
func TestKnownSettingsAreCompared(t *testing.T) {
	home := t.TempDir()
	was := owner
	owner = func() (*user.User, error) { return &user.User{HomeDir: home, Username: "dana"}, nil }
	defer func() { owner = was }()
	for _, name := range []string{
		"DIR/.hg/hgrc", "DIR/.yarnrc", "DIR/.yarnrc.yml", "DIR/Makefile", "DIR/justfile", "DIR/bunfig.toml", "DIR/deno.json", "DIR/deno.jsonc", "DIR/.git/hooks/pre-commit",
		"HOME/.gitconfig", "HOME/.config/git/config", "HOME/.hgrc", "HOME/.npmrc", "HOME/.curlrc", "HOME/.wgetrc", "HOME/.ssh/config",
	} {
		for _, there := range []bool{false, true} {
			dir := t.TempDir()
			file(t, folder(t, dir, ".git"), "config", "")
			path := strings.NewReplacer("DIR", dir, "HOME", home).Replace(name)
			folder(t, filepath.Dir(path))
			if there {
				file(t, filepath.Dir(path), filepath.Base(path), "one")
			} else if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}
			files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: dir})
			if !files.Same() {
				t.Fatalf("%s changed by itself", name)
			}
			if file(t, filepath.Dir(path), filepath.Base(path), "two"); files.Same() {
				t.Errorf("%s, there before: %t: nobody noticed", name, there)
			}
		}
	}
}

// A submodule has settings of its own. Those of the repository around it aren't
// read for it.
func TestTheRepositoryAroundASubmoduleDoesNotCount(t *testing.T) {
	top := t.TempDir()
	own := folder(t, top, ".git", "modules", "part")
	file(t, own, "config", "one")
	file(t, folder(t, top, ".git"), "config", "one")
	file(t, folder(t, top, "part"), ".git", "gitdir: ../.git/modules/part\n")
	files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: filepath.Join(top, "part")})
	if file(t, filepath.Join(top, ".git"), "config", "two"); !files.Same() {
		t.Error("refused for the settings of another repository")
	}
	if file(t, folder(t, own, "hooks"), "pre-commit", "two"); files.Same() {
		t.Error("nobody noticed a hook")
	}
}
