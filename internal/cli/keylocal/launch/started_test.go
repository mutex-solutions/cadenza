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
		{Argv: []string{"cat", "[ -f ./later ] && . ./later"}}, {Argv: []string{"cat", "-F", "a=@later;type=x"}},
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

// Guesses may use up what is read. The settings are compared by their contents
// all the same, also one that was a guess before.
func TestGuessesTakeNoRoomFromTheSettings(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"one", "two", "three"} {
		if err := os.Truncate(file(t, dir, name, ""), 200<<20); err != nil { // takes no room on the disk
			t.Fatal(err)
		}
	}
	if err := os.Truncate(file(t, dir, "rest", ""), MostGiven-400<<20); err != nil {
		t.Fatal(err)
	}
	file(t, dir, ".npmrc", "a=1")
	file(t, dir, "package.json", "{}")
	files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh", "-c", "cat one two three rest package.json"}, Folder: dir})
	for _, name := range []string{".npmrc", "package.json"} {
		at := slices.IndexFunc(files, func(f File) bool { return f.Name == name && f.Above != "" })
		if at < 0 || files[at].Unread || files[at].Sum == "" {
			t.Errorf("%s isn't compared by its contents", name)
		}
	}
	file(t, dir, ".npmrc", "a=1") // written again, word for word
	if !files.Same() {
		t.Error("the same settings count as others")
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

// It follows it once: what lies in that folder leads nowhere else.
func TestTheCommonFolderOfAGitFolderIsFollowedOnce(t *testing.T) {
	top := t.TempDir()
	config := file(t, folder(t, top, "other"), "config", "one")
	file(t, filepath.Dir(config), "commondir", "../decoy\n")
	file(t, folder(t, top, "decoy"), "config", "one")
	file(t, folder(t, top, "main", ".git"), "commondir", "../../other\n")
	files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: filepath.Join(top, "main")})
	if file(t, filepath.Dir(config), "config", "two"); files.Same() {
		t.Error("nobody noticed")
	}
}

// Where the words before a command could change what starts, or where, nothing
// is asked. The plain ways work.
func TestAnUnsureStartIsRefused(t *testing.T) {
	dir := t.TempDir()
	bin := folder(t, dir, "bin")
	for _, name := range []string{"env", "sudo", "doas", "unshare", "timeout"} {
		file(t, bin, name, "fixture")
	}
	look := func(line string) error {
		argv := strings.Split(line, "|")
		files, err := Look(keywire.Request{Program: filepath.Join(bin, argv[0]), Argv: argv, Folder: dir})
		files.Close()
		return err
	}
	for line, word := range map[string]string{
		"env|-C|sub|sh|x": "-C", "env|--chdir=sub|sh|x": "--chdir=sub", "env|--ch|sub|sh": "--ch", "env|-S|sh x": "-S", "env|--split-string=sh x": "--split-string=sh x",
		"env|-iC|sub|sh": "-iC", "env|-vS|sh x": "-vS", "env|A=1|PATH=sub|sh|x": "PATH=sub", "env|-|sh": "-", "timeout|60|env|-C|sub|sh": "-C",
		"sudo|-D|sub|sh": "-D", "sudo|--chdir=sub|sh": "--chdir=sub", "sudo|-nD|sub|sh": "-nD", "sudo|-R|sub|sh": "-R", "sudo|-u|dana|sh": "-u", "sudo|-i": "-i", "sudo|PATH=sub|sh": "PATH=sub",
		"doas|-C|sub|sh": "-C", "unshare|--wd=sub|sh": "--wd=sub", "unshare|-rw|sub|sh": "-rw", "unshare|--root=sub|sh": "--root=sub",
	} {
		var unsure *UnsureStartError
		if err := look(line); !errors.As(err, &unsure) || unsure.Word != word {
			t.Errorf("%s: %v, want it to name %s", line, err, word)
		}
	}
	for _, line := range []string{
		"env|A=1|sh|-c|env -C x", "env|--|sh", "env|sh|-S", "sudo|-nE|sh", "sudo|-udana|sh", "sudo|--user=dana|sh", "unshare|-rn|sh", "unshare|--map-root-user|sh", "timeout|-s|KILL|60|sh",
	} {
		if err := look(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
}

// Options before a script don't hide it.
func TestAScriptBehindOptionsIsJudgedToo(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(file(t, dir, "shut", "exit 1"), 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(filepath.Join(dir, "shut")); err == nil {
		f.Close()
		t.Skip("this user can read every file")
	}
	for line, refused := range map[string]bool{"sh|shut": true, "sh|-e|shut": true, "sh|-eu|shut": true, "sh|-c|cat shut": false, "sh|-ec|cat shut": false} {
		var unclear *UnclearError
		argv := strings.Split(line, "|")
		files, err := Look(keywire.Request{Program: "/bin/sh", Argv: argv, Folder: dir})
		files.Close()
		if errors.As(err, &unclear) != refused || !refused && err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
}

// The program and what runs it take their room as every other file does.
func TestTheProgramCountsToo(t *testing.T) {
	dir := wholeDir(t)
	runner := file(t, dir, "runner", "fixture")
	script := file(t, dir, "script", "#!"+runner+"\n")
	argv := []string{"script"}
	for _, name := range []string{"one", "two"} {
		argv = append(argv, file(t, dir, name, ""))
	}
	for _, path := range append([]string{runner, script}, argv[1:]...) {
		if err := os.Truncate(path, 200<<20); err != nil { // takes no room on the disk
			t.Fatal(err)
		}
	}
	files, err := Look(keywire.Request{Program: script, Argv: argv, Folder: dir})
	files.Close()
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("800 MB: %v", err)
	}
}

// A program may tidy a path from the home before it opens it, and the home may
// be a link.
func TestAPathFromTheHomeIsAlsoTidied(t *testing.T) {
	top := t.TempDir()
	home := filepath.Join(top, "home")
	if err := os.Symlink(folder(t, top, "disk", "dana"), home); err != nil {
		t.Fatal(err)
	}
	was := owner
	owner = func() (*user.User, error) { return &user.User{HomeDir: home, Username: "dana"}, nil }
	defer func() { owner = was }()
	file(t, top, "x", "one")
	files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "~/../x"}, Folder: t.TempDir()})
	if file(t, top, "x", "two"); files.Same() {
		t.Error("nobody noticed")
	}
}
