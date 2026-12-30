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

// tools lays out a folder as Homebrew, nvm and mise do: an interpreter, and
// beside it links to scripts for it.
func tools(t *testing.T) (dir, bin string) {
	t.Helper()
	dir = wholeDir(t)
	bin = folder(t, dir, "node@26", "bin")
	file(t, bin, "own-node", "fixture")
	file(t, bin, "gh", "fixture")
	file(t, folder(t, dir, "node@26", "lib"), "npm-cli.js", "#!/usr/bin/env own-node\none")
	if err := os.Symlink("../lib/npm-cli.js", filepath.Join(bin, "npm")); err != nil {
		t.Fatal(err)
	}
	file(t, bin, "pip", "#!"+bin+"/own-node\none")
	file(t, bin, "brew", "#!/usr/bin/env -S own-node --flag\n")
	return dir, bin
}

// words splits a command. _ is a space within a word, and BIN the folder bin,
// whose own name may have a _ in it.
func words(command, bin string) []string {
	argv := strings.Fields(command)
	for i, word := range argv {
		argv[i] = strings.ReplaceAll(strings.ReplaceAll(word, "_", " "), "BIN", bin)
	}
	return argv
}

// An ordinary tool finds its interpreter beside itself. Both are remembered.
func TestOrdinaryToolsRunAndAreCompared(t *testing.T) {
	for _, c := range []struct{ program, argv, changed string }{
		{"npm", "npm publish", "bin/own-node"}, {"npm", "npm publish", "lib/npm-cli.js"}, {"pip", "pip install x", "bin/own-node"},
		{"own-node", "own-node BIN/npm publish", "lib/npm-cli.js"},
		{"/bin/sh", "sh -c BIN/own-node\tBIN/npm\tpublish", "lib/npm-cli.js"},
	} {
		dir, bin := tools(t)
		program := c.program
		if !filepath.IsAbs(program) {
			program = bin + "/" + program
		}
		argv := words(strings.ReplaceAll(c.argv, "\t", "_"), bin)
		files := looked(t, keywire.Request{Program: program, Argv: argv, Folder: folder(t, dir, "work")})
		if !files.Same() {
			t.Fatalf("%q changed by itself", argv)
		}
		if file(t, dir+"/node@26", c.changed, "#!/usr/bin/env own-node\ntwo"); files.Same() {
			t.Errorf("%q: nobody noticed %s", argv, c.changed)
		}
	}
}

// What is only found by a name refuses nothing, whatever its first line says.
// It is compared all the same.
func TestAWordRefusesNoCommand(t *testing.T) {
	for _, c := range []struct {
		argv    string
		changed string
	}{
		{"BIN/gh issue list --label brew", "node@26/bin/brew"},
		{"BIN/gh pr list", "work/list.sh"},
		{"BIN/gh get -n app", "work/app/index.js"},
		{"BIN/gh commit -m fix_deploy_now", "work/deploy"},
		{"BIN/gh please_deploy", "work/deploy"},
		{"/bin/sh ./deploy", "work/deploy"},
		{"/bin/sh -c ./deploy", "work/deploy"},
	} {
		dir, bin := tools(t)
		work := folder(t, dir, "work")
		for _, name := range []string{"list.sh", "deploy", "app/index.js"} {
			folder(t, work, "app")
			file(t, work, name, "#!/usr/bin/env -S no-such -e\n")
		}
		argv := words(c.argv, bin)
		files, err := Look(keywire.Request{Program: argv[0], Argv: argv, Folder: work})
		if err != nil {
			t.Errorf("%q: %v", argv, err)
			continue
		}
		if !files.Same() {
			t.Errorf("%q changed by itself", argv)
		}
		if file(t, dir, c.changed, "two"); files.Same() {
			t.Errorf("%q: nobody noticed %s", argv, c.changed)
		}
		files.Close()
	}
}

// What a program starts for the command counts as the program itself does.
func TestWhatIsPassedOnIsJudgedStrictly(t *testing.T) {
	dir, bin := tools(t)
	passer := func(name string) string { return file(t, bin, name, "fixture") }
	timeout, env := passer("timeout"), passer("nice")
	// Names of their own: a system folder may have an npm, and it comes first.
	file(t, bin, "own-tool", "#!/usr/bin/env own-node\none")
	file(t, bin, "own-odd", "#!/usr/bin/env -S own-node --flag\n")
	odd := file(t, dir, "odd", "#!/usr/bin/env -S no-such -e\n")
	for _, argv := range [][]string{{timeout, "60", "./odd"}, {env, "-n", "5", timeout, "60", odd}, {timeout, "60", "own-odd"}} {
		var unclear *UnclearError
		if files, err := Look(keywire.Request{Program: argv[0], Argv: argv, Folder: dir}); !errors.As(err, &unclear) {
			t.Errorf("%q: %v", argv, err)
			files.Close()
		}
	}
	files := looked(t, keywire.Request{Program: timeout, Argv: []string{"timeout", "60", "own-tool", "publish"}, Folder: dir})
	if file(t, bin, "own-node", "two"); files.Same() {
		t.Error("nobody noticed another interpreter of what is passed on")
	}
}

// ~ is the home that the program gets, not the one that the caller says.
func TestTheHomeOfTheProgramCounts(t *testing.T) {
	home, decoy := t.TempDir(), t.TempDir()
	was := owner
	owner = func() (*user.User, error) { return &user.User{HomeDir: home, Username: "dana"}, nil }
	defer func() { owner = was }()
	t.Setenv("HOME", decoy)
	for _, plan := range []keywire.Request{
		{Program: "/bin/cat", Argv: []string{"cat"}, Vars: []string{"KUBECONFIG=~/kube"}},
		{Program: "/bin/sh", Argv: []string{"sh", "-c", ". ~/kube"}},
		{Program: "/bin/sh", Argv: []string{"sh", "-c", `. "$HOME/kube"`}},
		{Program: "/bin/sh", Argv: []string{"sh", "-c", ". ${HOME}/kube"}},
	} {
		file(t, home, "kube", "one")
		plan.Folder = t.TempDir()
		files := looked(t, plan)
		if file(t, home, "kube", "two"); files.Same() {
			t.Errorf("%q %q: nobody noticed", plan.Argv, plan.Vars)
		}
	}
}

// A file that a word names must not come later, wherever the word stands.
func TestAMissingFileInAListMustNotComeLater(t *testing.T) {
	for _, plan := range []keywire.Request{
		{Argv: []string{"cat"}, Vars: []string{"KUBECONFIG=DIR/later:DIR/real"}},
		{Argv: []string{"cat", "[ -f ./later ] && . ./later"}}, {Argv: []string{"cat", "-snflater"}}, {Argv: []string{"cat", "-F", "a=@later;type=x"}},
	} {
		dir := t.TempDir()
		file(t, dir, "real", "")
		plan.Program, plan.Folder = "/bin/cat", dir
		for i := range plan.Vars {
			plan.Vars[i] = strings.ReplaceAll(plan.Vars[i], "DIR", dir)
		}
		files := looked(t, plan)
		if !files.Same() {
			t.Fatal("changed by itself")
		}
		if file(t, dir, "later", ""); files.Same() {
			t.Errorf("%q %q: nobody noticed", plan.Argv, plan.Vars)
		}
		if slices.ContainsFunc(files, func(f File) bool { return f.Gone && strings.HasSuffix(f.Path, ".js") }) {
			t.Error("each ending is remembered as missing")
		}
	}
}

// A long text has a thousand words. Each costs a few looks, not a hundred.
func TestALongArgumentCostsFewLooks(t *testing.T) {
	dir := t.TempDir()
	program := file(t, folder(t, dir, "bin"), "tool", "fixture")
	var text strings.Builder
	for i := range 1000 {
		text.WriteString(`{"` + string(rune('a'+i%26)) + strings.Repeat("x", i%7) + `.b":` + strings.Repeat("1", i%5+1) + `},`)
	}
	looks := 0
	was := look
	look = func(path string) (os.FileInfo, error) { looks++; return was(path) }
	defer func() { look = was }()
	looked(t, keywire.Request{Program: program, Argv: []string{"tool", "-d", text.String()[:8000]}, Folder: dir})
	if looks == 0 || looks > 10_000 {
		t.Errorf("%d looks", looks)
	}
}

// A guess that doesn't fit into what is read is compared by its size and times.
func TestAGuessIsNeverTooLarge(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"one", "two", "three"} {
		if err := os.Truncate(file(t, dir, name, ""), 200<<20); err != nil { // takes no room on the disk
			t.Fatal(err)
		}
	}
	files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "one two three"}, Folder: dir})
	if !files.Same() || !slices.Contains(files.paths(), dir+"/three") {
		t.Fatalf("remembered %q", files.paths())
	}
	if file(t, dir, "three", "x"); files.Same() {
		t.Error("nobody noticed")
	}
}

// git follows commondir also where .git is a folder.
func TestTheCommonFolderOfAGitFolderIsFollowed(t *testing.T) {
	top := t.TempDir()
	config := file(t, folder(t, top, "other"), "config", "one")
	file(t, folder(t, top, "main", ".git"), "commondir", "../../other\n")
	files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: filepath.Join(top, "main")})
	if file(t, filepath.Dir(config), "config", "two"); files.Same() {
		t.Error("nobody noticed")
	}
}
