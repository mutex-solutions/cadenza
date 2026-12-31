//go:build linux || darwin

package launch

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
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
	file(t, bin, "node-99", "fixture")
	file(t, bin, "gh", "fixture")
	file(t, folder(t, dir, "node@26", "lib"), "npm-cli.js", "#!/usr/bin/env node-99\none")
	if err := os.Symlink("../lib/npm-cli.js", filepath.Join(bin, "npm")); err != nil {
		t.Fatal(err)
	}
	file(t, bin, "pip", "#!"+bin+"/node-99\none")
	file(t, bin, "brew", "#!/usr/bin/env -S node-99 --flag\n")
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
		{"npm", "npm publish", "bin/node-99"}, {"npm", "npm publish", "lib/npm-cli.js"}, {"pip", "pip install x", "bin/node-99"},
		{"node-99", "node-99 BIN/npm publish", "lib/npm-cli.js"},
		{"/bin/sh", "sh -c BIN/node-99\tBIN/npm\tpublish", "lib/npm-cli.js"},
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
		if file(t, dir+"/node@26", c.changed, "#!/usr/bin/env node-99\ntwo"); files.Same() {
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
	file(t, bin, "own-tool", "#!/usr/bin/env node-99\none")
	file(t, bin, "own-odd", "#!/usr/bin/env -S node-99 --flag\n")
	odd := file(t, dir, "odd", "#!/usr/bin/env -S no-such -e\n")
	for _, argv := range [][]string{{timeout, "60", "./odd"}, {env, "-n", "5", timeout, "60", odd}, {timeout, "60", "own-odd"}} {
		var unclear *UnclearError
		if files, err := Look(keywire.Request{Program: argv[0], Argv: argv, Folder: dir}); !errors.As(err, &unclear) {
			t.Errorf("%q: %v", argv, err)
			files.Close()
		}
	}
	files := looked(t, keywire.Request{Program: timeout, Argv: []string{"timeout", "60", "own-tool", "publish"}, Folder: dir})
	if file(t, bin, "node-99", "two"); files.Same() {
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
	for _, name := range []string{"env", "genv", "timeout", "gtimeout", "nice", "nohup", "gh", "1e3", "a=b"} {
		file(t, bin, name, "fixture")
	}
	for link, name := range map[string]string{"own-env": "env", "own-sh": "/bin/sh"} { // by its real name each counts
		if err := os.Symlink(name, filepath.Join(bin, link)); err != nil {
			t.Fatal(err)
		}
	}
	const passed = "nice|-n|5|"
	look := func(line string) error {
		argv := strings.Split(line, "|")
		files, err := Look(keywire.Request{Program: filepath.Join(bin, argv[0]), Argv: argv, Folder: dir})
		files.Close()
		return err
	}
	for line, word := range map[string]string{
		"env|-C|sub|sh|x": "-C", "env|--chdir=sub|sh|x": "--chdir=sub", "env|--ch|sub|sh": "--ch", "env|-S|sh x": "-S", "env|--split-string=sh x": "--split-string=sh x",
		"env|-iC|sub|sh": "-iC", "env|-vS|sh x": "-vS", "env|A=1|PATH=sub|sh|x": "PATH=sub", "env|-|sh": "-", "timeout|60|env|-C|sub|sh": "-C", "genv|-C|sub|sh": "-C",
		// env takes each word with a = for a variable, also one that looks like a path.
		"env|bin/a=b|sh": "bin/a=b", "env|=b|sh": "=b",
		// A long option may be cut short, and one that isn't known says nothing of the word after it.
		"timeout|--k|5|sh": "--k", "timeout|--z|1|sh": "--z", "timeout|-f|--z|1|sh": "--z", "nice|--adj|5|sh": "--adj", "nohup|--z|sh": "--z",
		"nice|-10x|sh": "-10x", "nice|-]|sh": "-]", "nice|--10|sh": "--10", "timeout|5|--|sh": "--",
		// Without a time that is known the word after it isn't known either.
		"timeout|1e3|sh": "1e3", "timeout|gh|sh": "gh", "gtimeout|1e3|sh": "1e3",
		// More of them in a row than are followed.
		strings.Repeat(passed, 8) + "env|-C|sub|sh": "env", strings.Repeat("env|", 8) + "env|sh": "env",
		// The first word that is no option is what starts.
		"env|no-such|sh": "no-such", "own-env|-C|sub|sh": "-C", "timeout|60|own-env|-C|sub|sh": "-C",
	} {
		var unsure *UnsureStartError
		if err := look(line); !errors.As(err, &unsure) || unsure.Word != word {
			t.Errorf("%s: %v, want it to name %s", line, err, word)
		}
	}
	for _, line := range []string{
		"env|A=1|sh|-c|env -C x", "env|sh|-e", "env|A=1|gh|-C", "timeout|-s|KILL|60|sh", "nice|-10|sh", "nice|-5|timeout|1|sh", "nohup|sh",
		strings.Repeat(passed, 7) + "sh", "timeout|60",
	} {
		if err := look(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
}

// BusyBox's nice reads one option and its nohup none, not even a --, and starts
// the word after that. So no program is told a -- before the command, and nice
// one option at most. Behind the command each word is the command's own.
func TestNoWordStandsBeforeTheCommandThatOneOfThemWouldStart(t *testing.T) {
	dir := t.TempDir()
	bin := folder(t, dir, "bin")
	for _, name := range []string{"env", "nohup", "nice", "timeout", "gtimeout", "gh", "npm", "make", "curl", "--", "-n", "-5"} {
		file(t, bin, name, "fixture")
	}
	for line, word := range map[string]string{
		"env|--|gh": "--", "env|--|A=1|gh": "--", "env|A=1|--|gh": "--", "nohup|--|gh": "--", "nohup|--|--|gh": "--",
		"nice|--|gh": "--", "nice|-5|--|gh": "--", "nice|-n|5|--|gh": "--", "nice|--adjustment=5|--|gh": "--",
		"timeout|--|5|gh": "--", "timeout|-k|5|--|5|gh": "--", "timeout|5|--|gh": "--", "gtimeout|--|5|gh": "--",
		"nice|-5|-5|gh": "-5", "nice|-n|5|-n|5|gh": "-n", "nice|-n5|-5|gh": "-5", "nice|--adjustment|5|-n|5|gh": "-n",
		"env|A=1|nohup|--|gh": "--", "timeout|5|nice|-5|-5|gh": "-5",
		"env|gh|--|x": "", "env|A=1|gh|--|x": "", "nohup|npm|run|x|--|--flag": "", "npm|run|x|--|--flag": "", "timeout|-k|5|-s|KILL|30|curl|--|x": "",
		"nice|-10|make": "", "nice|-n|5|make|-n|5": "", "nice|--adjustment=5|make|--": "", "nice|make": "", "nice|-5|nice|-5|make": "",
	} {
		argv := strings.Split(line, "|")
		files, err := Look(keywire.Request{Program: filepath.Join(bin, argv[0]), Argv: argv, Folder: dir})
		files.Close()
		var unsure *UnsureStartError
		if word == "" && err != nil || word != "" && (!errors.As(err, &unsure) || unsure.Word != word || unsure.Through) {
			t.Errorf("%s: %v, want it to name %q", line, err, word)
		}
	}
}

// Nothing is given through a program with ways of its own to choose what it
// starts, whatever its options are, and by whatever name it is called.
func TestAProgramIsNotStartedThroughOneWithManyWays(t *testing.T) {
	dir := t.TempDir()
	bin := folder(t, dir, "bin")
	for _, name := range []string{"env", "nice", "many-programs"} {
		file(t, bin, name, "fixture")
	}
	folder(t, bin, "more")
	for _, name := range []string{"ionice", "setsid", "stdbuf", "time", "xargs", "flock", "caffeinate", "chrt", "taskset", "unshare", "sudo", "doas", "gxargs"} {
		file(t, bin, name, "fixture")
		for link, to := range map[string]string{"to-" + name: name, "more/" + name: "../many-programs"} { // by either name it counts
			if err := os.Symlink(to, filepath.Join(bin, link)); err != nil {
				t.Fatal(err)
			}
		}
		for _, line := range []string{name, name + "|sh", name + "|--sh|/bin/true|sh", "to-" + name + "|sh", "more/" + name + "|sh", "nice|" + name + "|sh", "env|A=1|to-" + name + "|1|sh"} {
			argv := strings.Split(line, "|")
			files, err := Look(keywire.Request{Program: filepath.Join(bin, argv[0]), Argv: argv, Folder: dir})
			files.Close()
			var unsure *UnsureStartError
			if !errors.As(err, &unsure) || unsure.Word != strings.TrimPrefix(name, "g") {
				t.Errorf("%s: %v, want it to name %s", line, err, name)
			}
		}
	}
}

// A file that is many programs is refused under its own name. A link to it is the
// program that the link is called, on Alpine every one of them. BusyBox and toybox
// also know themselves by a longer name.
func TestAFileOfManyProgramsIsTheOneThatItsLinkSays(t *testing.T) {
	refused := func(err error) string {
		var unsure *UnsureStartError
		if errors.As(err, &unsure) {
			return unsure.Word
		}
		return ""
	}
	for _, many := range []string{"busybox", "toybox", "coreutils", "busybox.static", "busybox1", "toybox-x86_64"} {
		dir := t.TempDir()
		bin := folder(t, dir, "bin")
		file(t, bin, many, "fixture")
		file(t, bin, "gh", "fixture")
		for _, name := range []string{"env", "nice", "nohup", "timeout", "ls", "cat", "sh", "xargs", "sudo", "busybox2", "own-name"} {
			if err := os.Symlink(many, filepath.Join(bin, name)); err != nil {
				t.Fatal(err)
			}
		}
		for line, word := range map[string]string{
			many: many, many + "|sh": many, many + "|env|gh": many, many + "|--list": many, "nice|" + many + "|sh": many, "env|A=1|" + many + "|env|-C|sub|gh": many,
			"xargs|gh": "xargs", "sudo|gh": "sudo", "timeout|5|xargs|gh": "xargs", "busybox2|env|gh": "busybox2", "own-name|gh": "",
			"ls": "", "ls|-l": "", "cat|x": "", "nice|ls": "", "sh|-c|gh": "",
			"env|gh": "", "env|A=1|gh": "", "nice|-n|5|gh": "", "nohup|gh": "", "timeout|5|gh": "", "nice|env|timeout|5|gh": "",
			"env|-C|sub|gh": "-C", "timeout|1e3|gh": "1e3", "nice|--z|gh": "--z",
		} {
			argv := strings.Split(line, "|")
			files, err := Look(keywire.Request{Program: filepath.Join(bin, argv[0]), Argv: argv, Folder: dir})
			files.Close()
			if got := refused(err); got != word || word == "" && err != nil {
				t.Errorf("%s: %v, want it to name %q", line, err, word)
			}
		}
	}
}

// bunxes lays out bun with links to it, some of which make it bunx.
func bunxes(t *testing.T) (dir, bin string) {
	t.Helper()
	dir = t.TempDir()
	bin = folder(t, dir, "bin")
	far := folder(t, dir, "far", "away")
	folder(t, dir, "own")
	for _, name := range []string{"bun", "env", "nice", "nohup", "timeout", "own/bunx", "own/mybunx", "own/bun-1.5.0-canary.1", "own/bun.exe", "npx", "gh"} {
		file(t, folder(t, bin, filepath.Dir(name)), filepath.Base(name), "fixture")
	}
	for name, to := range map[string]string{"bunx": "bun", "other": "bunx", "another": "../far/link", "mybunx": "bun", "bunx-1.2": "bun", "to-own": "own/bunx", "to-bun": "bun", "../far/link": "away/../../bin/bunx"} {
		if err := os.Symlink(to, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(far, filepath.Join(bin, "in")); err != nil { // .. behind it is far, not bin
		t.Fatal(err)
	}
	if err := os.Symlink("in/../link", filepath.Join(bin, "through")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cowsay", "cowsay@1.2", "s.ts"} {
		file(t, dir, name, "")
	}
	return dir, bin
}

// Nothing is given to bun, nor to bunx, which is bun by each name that ends so: also
// behind links, and whatever files there are.
func TestNothingIsGivenThroughBun(t *testing.T) {
	dir, bin := bunxes(t)
	look := func(program string, argv ...string) error {
		files, err := Look(keywire.Request{Program: filepath.Join(bin, program), Argv: argv, Folder: dir})
		files.Close()
		return err
	}
	refused := func(err error) bool {
		var unsure *UnsureStartError
		return errors.As(err, &unsure) && unsure.Why == NotGiven && strings.Contains(unsure.By, "bun")
	}
	for _, name := range []string{"bunx", "other", "another", "through", "mybunx", "bunx-1.2", "own/bunx", "to-own", "bun", "to-bun", "own/mybunx", "own/bun-1.5.0-canary.1", "own/bun.exe"} {
		for _, words := range []string{"", "cowsay", "cowsay@1.2", "./s.ts", "--bun|s.ts", "--version", "--help"} {
			for _, before := range []string{"", "env|", "env|A=1|", "nice|-n|5|", "nohup|", "timeout|5|", "env|nice|timeout|5|"} {
				argv := strings.Split(strings.TrimSuffix(before+"./bin/"+name+"|"+words, "|"), "|")
				if before == "" {
					argv[0] = name
				}
				if err := look(cmp.Or(strings.Split(before, "|")[0], name), argv...); !refused(err) {
					t.Errorf("%q: %v", argv, err)
				}
			}
		}
	}
	if err := look("bun", "bunx", "./s.ts"); !refused(err) {
		t.Errorf("bun, called bunx: %v", err)
	}
	for _, line := range []string{"npx|bunx", "gh|bunx", "npx|bun"} {
		if argv := strings.Split(line, "|"); look(argv[0], argv...) != nil {
			t.Errorf("%s: %v", line, look(argv[0], argv...))
		}
	}
}

// A link may be called like anything. What it leads to runs, so a passer is one only by
// the name of its file, and nothing is given to bun, deno, Rscript, fish and the like by
// any name on the way there.
func TestALinkDoesNotMakeAnotherProgramOfIt(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "s", "")
	passing := []string{"env", "genv", "nohup", "nice", "timeout", "gtimeout", "time", "sudo", "xargs"}
	links := append([]string{"bash", "sh", "python3", "node", "perl", "ls", "bunx", "deno", "Rscript"}, passing...)
	never := []string{"bun", "bunx", "Bun", "BUNX", "bun.EXE", "bun-profile", "bun-debug", "bun-v1.2", "bun-.exe", "bun1.5", "bunx-1.2", "mybunx", "mybunx.exe", "deno", "Deno", "deno-2.9", "deno.exe", "Rscript", "rscript", "Rscript-4.5", "csh", "tcsh", "fish", "fish-4.0", "nu", "nu.exe", "pwsh", "pwsh-preview", "osascript", "lua", "lua5.4", "luajit-2.1.0-beta3", "tclsh8.6", "TCLSH"}
	other := []string{"tool", "bash", "bundle", "bunyan", "denote", "R", "luarocks", "fisher", "numbat"}
	at := folder(t, dir, "real")
	for _, name := range append(never, other...) {
		file(t, at, name, "fixture")
	}
	for _, name := range []string{"env", "busybox", "coreutils"} {
		file(t, at, name, "fixture")
	}
	look := func(program string, words ...string) error {
		files, err := Look(keywire.Request{Program: program, Argv: append([]string{filepath.Base(program)}, words...), Folder: dir})
		files.Close()
		return err
	}
	link := func(name, to string) string {
		t.Helper()
		path := filepath.Join(folder(t, dir, "links", to+" as "+name), name)
		if err := os.Symlink(filepath.Join(at, to), path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, to := range never {
		for _, name := range append([]string{to}, links...) {
			for _, words := range [][]string{nil, {"./s"}, {"ls"}, {"5", "ls"}, {"-c", "true"}} {
				var unsure *UnsureStartError
				if err := look(link(name, to), words...); !errors.As(err, &unsure) {
					t.Errorf("%s, a link to %s, %q: %v, want it refused", name, to, words, err)
				}
				_ = os.RemoveAll(filepath.Join(dir, "links"))
			}
		}
	}
	for _, name := range passing {
		var unsure *UnsureStartError
		if err := look(link(name, "tool"), "./s"); !errors.As(err, &unsure) {
			t.Errorf("%s, a link to another program: %v, want it refused", name, err)
		}
		if err := look(filepath.Join(at, "env"), link(name, "R"), "./s"); !errors.As(err, &unsure) {
			t.Errorf("env %s, a link to another program: %v, want it refused", name, err)
		}
	}
	for _, name := range other {
		if err := look(filepath.Join(at, name), "./s"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, to := range []string{"env", "busybox", "coreutils"} { // these are what they are called
		if err := look(link("env", to), "A=1", filepath.Join(at, "tool"), "x"); err != nil {
			t.Errorf("env, a link to %s: %v", to, err)
		}
	}
}

// The file at the end counts too, behind as many links as the system follows.
func TestAChainOfLinksHidesNothing(t *testing.T) {
	dir := wholeDir(t)
	at, most := file(t, dir, "deno", "fixture"), mostLinks
	if runtime.GOOS == "darwin" {
		most = 32
	}
	for i := range most {
		next := filepath.Join(folder(t, dir, "chain"), strconv.Itoa(i))
		if err := os.Symlink(at, next); err != nil {
			t.Fatal(err)
		}
		at = next
	}
	var unsure *UnsureStartError
	files, err := Look(keywire.Request{Program: at, Argv: []string{at, "./s"}, Folder: dir})
	files.Close()
	if !errors.As(err, &unsure) || unsure.By != "deno" {
		t.Errorf("behind %d links: %v, want it refused", most, err)
	}
}

// spellings are the options of these letters and long names, each also in a pair
// and cut short, and a few that none of the programs has.
func spellings(letters, long string) []string {
	options := []string{"", "-", "--", "-]", "-*", "-[", "---", "-5x", "--5", "-+5"}
	for _, a := range letters {
		options = append(options, "-"+string(a))
		for _, b := range letters {
			options = append(options, "-"+string(a)+string(b))
		}
	}
	for _, name := range strings.Fields(long) {
		for n := range len(name) {
			options = append(options, "--"+name[:n+1])
		}
	}
	return options
}

// everyWay tries each option alone and with each value behind it, in a word of its
// own, glued and after a =, before what may follow.
func everyWay(options, values []string, try func(words ...string)) {
	tails := [][]string{{"own-tool"}, {"5", "own-tool"}, {"1e3", "own-tool"}, {"--", "5", "own-tool"}, {"--", "own-tool"}, {"-n", "5", "own-tool"}, {"-5", "own-tool"}, {"a=b", "own-tool"}, {"a/b=c", "own-tool"}, {"./a=b", "own-tool"}, {"--", "a=b", "own-tool"}, {"5", "--", "own-tool"}, {"infinity", "own-tool"}}
	for i, tail := range tails {
		try(tail...)
		for _, option := range options {
			try(append([]string{option}, tail...)...)
			for _, value := range values {
				if i > 6 { // enough to tell the value from what follows it
					break
				}
				try(append([]string{option, value}, tail...)...)
				try(append([]string{option + value}, tail...)...)
				try(append([]string{option + "=" + value}, tail...)...)
			}
		}
	}
}

// Each option of the programs that pass a command on, whole, cut short and glued
// to a value: where the command is accepted, the program that was looked at is
// the one that the real nice, nohup, timeout or env starts, this system's and
// BusyBox's. Every word that could be taken for a program is one here, and says
// only its own name.
func TestTheProgramThatIsLookedAtIsTheOneThatStarts(t *testing.T) {
	t.Run("installed", func(t *testing.T) { startsWhatWasLookedAt(t, exec.LookPath) })
	t.Run("busybox", func(t *testing.T) {
		busybox, err := exec.LookPath("busybox")
		if err != nil {
			t.Skip("no busybox in the PATH here: its env, nice, nohup and timeout weren't tried")
		}
		has, err := exec.CommandContext(t.Context(), busybox, "--list").Output()
		if err != nil {
			t.Skip("this busybox doesn't say which programs it is")
		}
		programs := strings.Fields(string(has)) // Ubuntu's has no nice and no nohup
		startsWhatWasLookedAt(t, func(name string) (string, error) {
			if !slices.Contains(programs, name) {
				return "", exec.ErrNotFound
			}
			return busybox, nil
		})
	})
}

// knowsLongWords: BusyBox has none, and a Mac's own nice says so and starts nothing.
func knowsLongWords(name, file string) bool {
	return !strings.HasPrefix(filepath.Base(file), "busybox") && (name != "nice" || runtime.GOOS != "darwin")
}

func startsWhatWasLookedAt(t *testing.T, find func(name string) (string, error)) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	folder(t, bin, "a")
	values := []string{"5", "1e3", "KILL"}
	for _, name := range append([]string{"own-tool", "a=b", "a/b=c", "infinity", "--", "-n", "-5"}, values...) {
		file(t, bin, name, "#!/bin/sh\necho \"$0\"\n")
	}
	for _, c := range []struct {
		name, letters, long string
		plain, more         []string // more is what BusyBox has no word for
	}{
		{"env", "0CPSaiuv", "argv0 block-signal chdir debug default-signal ignore-environment ignore-signal list-signal-handling null split-string unset",
			[]string{"own-tool", "A=1|own-tool", "A=1|B=|own-tool"}, nil},
		{"nice", "n05", "adjustment", []string{"own-tool", "-10|own-tool", "-n|10|own-tool", "-n10|own-tool"}, []string{"--adjustment=10|own-tool", "--adjustment|10|own-tool"}},
		{"nohup", "p", "help version", []string{"own-tool"}, nil},
		{"timeout", "fkpsv", "foreground kill-after preserve-status signal verbose",
			[]string{"5|own-tool", "-k|5|60|own-tool", "-k5|60|own-tool", "-s|KILL|60|own-tool", "-sKILL|60|own-tool"},
			[]string{"1.5m|own-tool", "--signal=KILL|--kill-after=5s|60|own-tool", "--foreground|--preserve-status|60|own-tool"}},
	} {
		installed, err := find(c.name)
		if err != nil {
			t.Logf("no %s here", c.name)
			continue
		}
		program := filepath.Join(bin, c.name)
		if err := os.Symlink(installed, program); err != nil {
			t.Fatal(err)
		}
		whole, err := filepath.EvalSymlinks(program)
		if err != nil {
			t.Fatal(err)
		}
		if knowsLongWords(c.name, whole) {
			c.plain = append(c.plain, c.more...)
		}
		_, path := searchPaths(systemDirs(), program)
		accepted := 0
		try := func(words ...string) (started string, ok bool) {
			l := looking{folder: bin, search: path}
			looked, _, err := l.passedOn(c.name, words)
			if err != nil || looked == "" {
				return "", false
			}
			accepted++
			cmd := exec.CommandContext(t.Context(), program, words...)
			cmd.Env, cmd.Dir = []string{"PATH=" + path, "HOME=" + dir}, bin
			out, _ := cmd.Output() // where it takes a value for none, nothing starts
			started = strings.TrimSpace(string(out))
			if started != "" && filepath.Clean(looked) != filepath.Join(bin, strings.TrimPrefix(started, bin)) {
				t.Errorf("%s %q: %s was looked at, %s started", c.name, words, looked, started)
			}
			return started, true
		}
		everyWay(spellings(c.letters, c.long), values, func(words ...string) { try(words...) })
		for _, line := range c.plain {
			if started, ok := try(strings.Split(line, "|")...); !ok || filepath.Base(started) != "own-tool" {
				t.Errorf("%s %s: accepted %t, started %q", c.name, line, ok, started)
			}
		}
		t.Logf("%s: %d accepted", c.name, accepted)
	}
}

// A number behind an interpreter's name changes nothing: what stands behind -c
// is no file.
func TestAnInterpreterWithItsVersionReadsTheSameOptions(t *testing.T) {
	bin := t.TempDir()
	if err := os.Chmod(file(t, bin, "shut", "exit 1"), 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(filepath.Join(bin, "shut")); err == nil {
		f.Close()
		t.Skip("this user can read every file")
	}
	for link, c := range map[string]struct{ name, option, other string }{"python": {"python3.12", "-c", "-u"}, "bash": {"bash-5.3", "-c", "-e"}, "perl": {"perl5.42.0", "-e", "-w"}} {
		file(t, bin, c.name, "fixture")
		if err := os.Symlink(c.name, filepath.Join(bin, link)); err != nil {
			t.Fatal(err)
		}
		for option, refused := range map[string]bool{c.option: false, c.other: true} {
			files, err := Look(keywire.Request{Program: filepath.Join(bin, link), Argv: []string{link, option, "shut"}, Folder: bin})
			files.Close()
			var unclear *UnclearError
			if errors.As(err, &unclear) != refused {
				t.Errorf("%s %s: %v", link, option, err)
			}
		}
	}
}

// Another file at the path is never read as if it were the one that is held.
func TestAnotherFileOfTheSameSizeIsNotTheOneThatIsHeld(t *testing.T) {
	dir := t.TempDir()
	path := file(t, dir, "tool", "one")
	files := looked(t, keywire.Request{Program: path, Argv: []string{"tool"}, Folder: dir})
	other, err := os.Stat(file(t, dir, "other", "two"))
	if err != nil {
		t.Fatal(err)
	}
	if sumOf(path, other) != "" || files[0].stays(other) || !files.Same() {
		t.Error("the file at the path was taken for the other one")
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
	for line, refused := range map[string]bool{"sh|shut": true, "sh|-e|shut": true, "sh|-eu|shut": true, "sh|-c|cat shut": false, "sh|-ec|cat shut": false, "own-sh|shut": true} {
		var unclear *UnclearError
		argv := strings.Split(line, "|")
		program := "/bin/sh"
		if argv[0] != "sh" { // a link to it
			if program = filepath.Join(dir, argv[0]); os.Symlink("/bin/sh", program) != nil {
				t.Fatal("no link")
			}
		}
		files, err := Look(keywire.Request{Program: program, Argv: argv, Folder: dir})
		files.Close()
		if errors.As(err, &unclear) != refused || !refused && err != nil || refused && !unclear.Shut {
			t.Errorf("%s: %v", line, err)
		}
	}
}

// The program and what runs it take their room as every other file does.
func TestTheProgramCountsToo(t *testing.T) {
	dir := wholeDir(t)
	runner := file(t, dir, "sh", "fixture")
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

// Settings and git's hooks have a bound of their own. Where there is more of
// them, nobody is asked.
func TestTooManySettingsAreRefused(t *testing.T) {
	for name, lay := range map[string][]string{"settings": {"package.json", ".npmrc"}, "hooks": {".git/hooks/one", ".git/hooks/two"}, "both": {"package.json", ".git/hooks/one"}} {
		for size, fits := range map[int64]bool{MostSettings/2 - 1<<20: true, MostSettings/2 + 1: false} { // the home has some too
			dir := t.TempDir()
			file(t, folder(t, dir, ".git"), "config", "")
			folder(t, dir, ".git", "hooks")
			for _, path := range lay {
				if err := os.Truncate(file(t, dir, path, ""), size); err != nil { // takes no room on the disk
					t.Fatal(err)
				}
			}
			files, err := Look(keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: dir})
			if fits != (err == nil) || !fits && !errors.Is(err, ErrTooLarge) || fits && !files.Same() {
				t.Errorf("%s, %d bytes each: %v", name, size, err)
			}
			files.Close()
		}
	}
}

// What the system says of a process is another file in each.
func TestWhatAProcessReadsOfItselfIsNotCompared(t *testing.T) {
	for _, path := range []string{"/proc/self/status", "/proc/thread-self/status", "/proc/self/../self/status"} {
		if files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", path}, Folder: t.TempDir()}); len(files.paths()) != 1 {
			t.Errorf("remembered %q", files.paths())
		}
	}
}
