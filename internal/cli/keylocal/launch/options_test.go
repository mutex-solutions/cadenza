//go:build linux || darwin

package launch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Real interpreters, those that this computer has: the word that is taken for the
// script is the file that runs. Each file prints its own name.
func TestTheWordTakenForTheScriptIsTheOneThatRuns(t *testing.T) {
	const shell = "echo NAME\n"
	for name, c := range map[string]struct {
		body  string
		lines []string
	}{
		"sh":      {shell, []string{"s", "-e|s", "-eu|s", "-e|-u|s", "s|-c|x", "-eo|errexit|s"}},
		"bash":    {shell, []string{"s", "-euo|pipefail|s", "-e|-o|pipefail|s", "-p|s", "s|x", "-E|s", "-Eeuo|pipefail|s", "-eEuo|pipefail|s"}},
		"zsh":     {shell, []string{"s", "-eu|s", "-o|pipefail|s"}},
		"dash":    {shell, []string{"s", "-eu|s", "-o|errexit|s"}},
		"python3": {"print('NAME')\n", []string{"s", "-u|s", "-B|-u|s", "-Es|s", "s|-c|x"}},
		"perl":    {"print \"NAME\\n\";\n", []string{"s", "-w|s", "-T|s", "s|-e|1"}},
		"ruby":    {"puts 'NAME'\n", []string{"s", "s|-e|1"}},
		"node":    {"console.log('NAME')\n", []string{"./s", "./s|-e|1"}},
		"php":     {"NAME", []string{"s", "s|-r|1"}},
	} {
		t.Run(name, func(t *testing.T) {
			installed := realOne(t, name)
			dir := wholeDir(t)
			for _, own := range []string{"s", "x"} {
				file(t, dir, own, strings.ReplaceAll(c.body, "NAME", own))
			}
			for _, line := range c.lines {
				words := strings.Split(line, "|")
				at, sure := scriptAt(kind(installed), words, onlyBash(installed))
				if !sure || at < 0 {
					t.Errorf("%s: the script is word %d, known: %t", line, at, sure)
					continue
				}
				cmd := exec.CommandContext(t.Context(), installed, words...)
				cmd.Env, cmd.Dir = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, dir
				if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != filepath.Base(words[at]) {
					t.Errorf("%s: %q was taken for the script, but this ran: %q, %v", line, words[at], out, err)
				}
			}
		})
	}
}

// Before a script only a few options are known, and code in the words only as
// their first option. Everything else is refused, whatever it would do.
func TestWhatIsNoScriptAndWhatIsNotKnown(t *testing.T) {
	dir := wholeDir(t)
	for _, name := range []string{"s", "s.js", "run", "inspect"} {
		file(t, dir, name, "")
	}
	folder(t, dir, "d")
	for name, c := range map[string]struct{ clear, refused string }{
		"bash":       {"-c x s;-c true;-c x s -i;-c x -- -i;--version;--help;-lc x;-ec x;-euc x;-euo pipefail -c x;-o pipefail s;s", "-c;-lc;-euo pipefail -c;-c -i x;-c -l x;-c +x x;-c -- x;-c x -i;-c x +x;-lc -i x;-euo pipefail -c -i x;--version -i;--help x -i;-s s;-s +s s;+e s;-- s;- s;-O extglob s;--norc s;--rcfile x s;-o x s;-o;-ce x;gone;d;--such s;--such;-Z s;"},
		"dash":       {"-c x;s;-eu s", "-s +s s;-- s;- s"},
		"zsh":        {"-c x;-euo pipefail s", "-f s;-s +s s"},
		"python3.14": {"-Ic x s;-Ic x -x;-Ic -x;-uIc x;-IBc x;-Im x -x;-Im x s;-PIm x;-uIm x;-u s;s;--version;--help", "-Ic;-Im;-c x;-uc x;-c x s;-Pc x;-Ec x;-I -c x;-m x s;-um x;-Pm x;-I -m x;--version s;--help s;-- s;-W ignore s;-X dev s;-mx;--check-hash-based-pycs s s;d;gone;--such s;-;-J x s"},
		"perl5.42.0": {"-e x;-lane x;-ne x;-w s;-T s;s", "-e;-ne;-e x -I. -Mx;-e -Mx x;-ne x -i s;-ne x s;-e x a;-e x --;-e x -- -Mx;-pe x ./s|;-lane x |./s;-ne x -- ./s|;-ne x a ./s|;-S s;-- s;-I x s;-Mx s;-x s;-s s;-E x;-ex;-d s;gone;d;--such"},
		"ruby3.4":    {"-e x;-ne x;s;--version", "-e;-ne x s;-e x a;-e x --;-e x -- -r;--version s;-e x -r ./s;-e -r x;-e x -e x;-w s;-S s;-C d s;-E utf-8 s;-rset s;-- s;-x s"},
		"node-22":    {"-e x;-p x;-pe x;--eval x;--print x;./s;s.js;--version;--help", "-p;-e;-pe;--eval;--print;-p --run x;-p x --run x;-p x -r ./s;-e x a;-e x ./s;-e x --;-e x -- -r ./s;-e x -- a;-p x a;-pe x a;--eval x a;--print x a;-e x a inspect ./s;-p -- ./s;-p - ./s;-pe x --test;-e x --run x;-e --run x;--eval x --import ./s;--print --test;--print x --test;--version --run x;--help --run x;-e x inspect;-e x inspect ./s;-p x inspect --run x;-pe x -- inspect ./s;--eval x -- inspect ./s;--help inspect ./s;--version inspect ./s;s;run s;inspect s;--no-warnings ./s;--experimental-policy s ./s;-r fs ./s;--import x ./s;-- ./s;--eval=x;-c ./s"},
		"nodejs":     {"-e x;-p x;./s", "-e;-e x a;-p x inspect ./s;--version inspect;run;s"},
		"php8.3":     {"-r x;s;--version", "-r;-r x a;-r x --;-r x -- -x;--version s;-r x -d extension=./s;-r -d x;-f s;-fs;-f -n s;-B x -F s;-S x;-n s;-- s"},
		"mksh":       {"-c x;s", "-s +s s;-eu s"},
	} {
		interpreter := file(t, dir, name, "fixture")
		look := func(line string) error {
			files, err := Look(keywire.Request{Program: interpreter, Argv: append([]string{name}, strings.Fields(line)...), Folder: dir})
			files.Close()
			return err
		}
		for line := range strings.SplitSeq(c.clear, ";") {
			if err := look(line); err != nil {
				t.Errorf("%s %s: %v", name, line, err)
			}
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(c.refused, ";"), ";") {
			var unsure *UnsureStartError
			if err := look(line); !errors.As(err, &unsure) || unsure.Through {
				t.Errorf("%s %s: %v, want it refused", name, line, err)
			}
		}
	}
	var unsure *UnsureStartError
	files, err := Look(keywire.Request{Program: filepath.Join(dir, "bash"), Argv: []string{"bash", "-e", "--such", "s"}, Folder: dir})
	files.Close()
	if !errors.As(err, &unsure) || unsure.Word != "--such" || unsure.By != "bash" {
		t.Errorf("the option isn't named: %v", err)
	}
}

// Real interpreters, those that this computer has: an option behind the code
// loads another file, so it is refused. Words that are none are the code's own.
func TestNoOptionStandsBehindTheCode(t *testing.T) {
	shell := struct{ loads, works []string }{
		[]string{"-c|-l|true", "-ec|-l|true"}, []string{"-c|echo code", "-c|echo code|name|arg", "-c|echo code|name|-l", "-c|echo code|--|-l"},
	}
	bash := shell
	bash.loads = append([]string{"-c|-i|true", "-c|-x|-l|true", "-euo|pipefail|-c|-i|true"}, shell.loads...)
	bash.works = append([]string{"-lc|echo code", "-euo|pipefail|-c|echo code"}, shell.works...)
	for name, c := range map[string]struct{ loads, works []string }{
		"bash": bash, "sh": shell, "dash": shell, "mksh": shell, "zsh": {[]string{"-c|-i|true"}, shell.works},
		"perl":    {[]string{"-e|1|-I.|-Mx", "-ne|1|-I.|-Mx", "-e|1|-Mlib=.|-Mx"}, []string{"-e|print q(code)", "-we|print q(code)"}},
		"ruby":    {[]string{"-e|1|-r|./x.rb", "-ne|1|-r./x.rb"}, []string{"-e|puts :code"}},
		"php":     {[]string{"-r|1;|-d|extension=./other.so"}, []string{"-r|echo 'code';"}},
		"node":    {[]string{"-e|1|-r|./x.js", "-p|1|--import|./x.js"}, []string{"-e|console.log('code')", "-p|'code'"}},
		"python3": {[]string{"-c|import x"}, []string{"-Ic|print('code')|-x", "-Ic|print('code')|-m|x"}},
	} {
		t.Run(name, func(t *testing.T) {
			installed, dir := realOne(t, name), wholeDir(t)
			for own, body := range map[string]string{
				"text": "code\n", ".bashrc": "echo other\n", ".profile": "echo other\n", ".zshrc": "echo other\n", "profile": "echo other\n",
				"x.pm": "print qq(other\\n); 1;\n", "x.rb": "puts :other\n", "x.js": "console.log('other')\n", "x.py": "print('other')\n",
			} {
				file(t, dir, own, body)
			}
			ran := func(words []string) string {
				cmd := exec.CommandContext(t.Context(), installed, words...)
				cmd.Env, cmd.Dir = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, dir
				out, _ := cmd.Output()
				return string(out)
			}
			look := func(words []string) error {
				files, err := Look(keywire.Request{Program: installed, Argv: append([]string{name}, words...), Folder: dir})
				files.Close()
				return err
			}
			for _, line := range c.loads {
				words := strings.Split(line, "|")
				if out := ran(words); !strings.Contains(out, "other") {
					t.Logf("%s here loads nothing with %s: %q", name, line, out)
				}
				var unsure *UnsureStartError
				if err := look(words); !errors.As(err, &unsure) || unsure.By == "" {
					t.Errorf("%s: %v, want it refused", line, err)
				}
			}
			for _, line := range c.works {
				words := strings.Split(line, "|")
				if out, err := ran(words), look(words); err != nil || !strings.Contains(out, "code") {
					t.Errorf("%s: %v, and it says %q", line, err, out)
				}
			}
		})
	}
}

// An interpreter goes by its name whatever stands behind its version, and on a Mac
// without upper and lower case. A first line still names only what it always could.
func TestNoInterpreterSlipsOutByItsName(t *testing.T) {
	dir := wholeDir(t)
	refused := func(name string) bool {
		t.Helper()
		files, err := Look(keywire.Request{Program: file(t, dir, name, "fixture"), Argv: []string{name, "--such", "s"}, Folder: dir})
		files.Close()
		var unsure *UnsureStartError
		return errors.As(err, &unsure)
	}
	for _, name := range []string{"python3.13t", "python3.14.0rc1", "luajit-2.1.0-beta3", "luajit-2.1.ROLLING", "ruby3.5-preview1", "node22.1.0-nightly", "php8.4RC1", "bash5.3-rc2", "perl5.43.1-RC", "pypy3.11-v7", "bun-1.5.0-canary.1", "Rscript-4.5.0-beta", "bunx1.5-canary"} {
		if !refused(name) {
			t.Errorf("%s isn't known", name)
		}
	}
	for _, name := range []string{"shellcheck", "bashate", "node_exporter", "python-config", "phpunit", "luarocks", "shfmt", "k3s", "gh"} {
		if refused(name) {
			t.Errorf("%s is taken for an interpreter", name)
		}
	}
	script := file(t, dir, "script", "#!"+file(t, dir, "bash5.real", "fixture")+"\n")
	var unclear *UnclearError
	if err := lookedAt(t, script, dir); !errors.As(err, &unclear) {
		t.Errorf("a first line names bash5.real: %v, want it refused", err)
	}
	for _, name := range []string{"BASH", "Python3", "NODE", "RSCRIPT", "Bunx"} {
		before := foldNames
		foldNames = true
		if !refused(name) || !readsSettings(filepath.Join(dir, name)) {
			t.Errorf("%s isn't known on a Mac", name)
		}
		foldNames = before
	}
}

// A file may be called like an option: with +e a shell takes the next word for
// the script, not that file.
func TestAFileCalledLikeAnOptionIsNotTheScript(t *testing.T) {
	for _, name := range []string{"bash", "sh", "zsh"} {
		t.Run(name, func(t *testing.T) {
			shell, dir := realOne(t, name), wholeDir(t)
			for _, own := range []string{"+e", "-e", "s"} {
				file(t, dir, own, "echo "+own+"\n")
			}
			cmd := exec.CommandContext(t.Context(), shell, "+e", "s")
			cmd.Env, cmd.Dir = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, dir
			if out, err := cmd.Output(); err != nil || string(out) != "s\n" {
				t.Fatalf("%s +e s runs another file: %q, %v", name, out, err)
			}
			var unsure *UnsureStartError
			files, err := Look(keywire.Request{Program: shell, Argv: []string{name, "+e", "s"}, Folder: dir})
			files.Close()
			if !errors.As(err, &unsure) || unsure.Word != "+e" {
				t.Errorf("%s +e s: %v, want +e refused", name, err)
			}
			if at, sure := scriptAt(name, []string{"-e", "s"}, false); at != 1 || !sure {
				t.Errorf("%s -e s: the script is word %d, %t", name, at, sure)
			}
		})
	}
}

// An interpreter that is only a script which looks for one isn't tried.
func TestAScriptThatLooksForAnInterpreterIsSkipped(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "python3", "#!/bin/sh\nexit 9\n")
	t.Setenv("PATH", dir)
	tried := false
	t.Run("one", func(t *testing.T) {
		realOne(t, "python3")
		tried = true
	})
	if tried {
		t.Error("it was tried")
	}
}

// A script that perl is given is judged by its first line: one that names
// something else than an interpreter is refused.
func TestTheScriptOfPerlIsJudged(t *testing.T) {
	dir := wholeDir(t)
	perl := file(t, dir, "perl", "fixture")
	other := file(t, dir, "other", "fixture")
	file(t, dir, "s", "#!"+other+"\n")
	file(t, dir, "plain", "print 1;\n")
	file(t, dir, "picture", "\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	for line, refused := range map[string]bool{
		"./s": true, "s": true, "-w|./s": true, "plain|./s": false, "plain": false, "plain|picture": false, "-e|1|./s": true, "-ne|1|picture": true, "-ne|1": false,
	} {
		files, err := Look(keywire.Request{Program: perl, Argv: append([]string{"perl"}, strings.Split(line, "|")...), Folder: dir})
		files.Close()
		if (err != nil) != refused {
			t.Errorf("perl %s: %v, want it refused: %t", line, err, refused)
		}
	}
}

// The real ones: none of these lines may start the other program unseen. Where
// Look accepts one, the script itself has to run.
func TestNoLineStartsWhatWasNotLookedAt(t *testing.T) {
	dir := wholeDir(t)
	other := file(t, dir, "p", "#!/bin/sh\necho other\n")
	for _, name := range []string{"s", "-s"} {
		file(t, dir, name, "#!"+other+"\n")
	}
	odd := folder(t, dir, "!e "+strings.TrimPrefix(dir, "/")) // sed takes a path for its program
	bySed := file(t, odd, "p", "#!/usr/bin/sed\n")
	for _, line := range []string{bySed + "|/etc/hostname", "perl|./s", "perl|./-s", "perl|-I|/etc/hosts|./s", "perl|--|-s", "perl|-I|-e|./s", "perl|-S|./s", "perl|-S|s", "dash|-s|+s|./s", "bash|gone"} {
		argv := strings.Split(line, "|")
		program := argv[0]
		if !filepath.IsAbs(program) {
			installed, err := exec.LookPath(program)
			if err != nil {
				t.Logf("no %s in the PATH here: it wasn't tried", program)
				continue
			}
			program = installed
		}
		files, err := Look(keywire.Request{Program: program, Argv: argv, Folder: dir})
		files.Close()
		if err == nil {
			t.Errorf("%s was accepted", line)
		}
	}
}

// Only these may stand in a first line, by the name there and by the one of the
// file that it leads to.
func TestAFirstLineNamesOneOfTheKnownInterpreters(t *testing.T) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	link := func(to, name string) string {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
		return name
	}
	known := []string{"sh", "bash", "dash", "zsh", "ksh93", "python3", "python3.14", "perl", "perl5.42.0", "ruby", "ruby3.4", "node", "php"}
	others := []string{"Rscript", "bun", "bunx", "deno", "lua5.4", "luajit", "tclsh8.6", "osascript", "fish", "nu", "pwsh", "csh", "tcsh", "sed", "gsed", "make", "gmake", "awk", "gawk", "mawk", "watch", "expect", "jq", "nft", "own-tool", "find", "ssh", "git", "tsx", "nix-shell", "env2"}
	for _, name := range slices.Concat(known, others) {
		file(t, bin, name, "fixture")
	}
	want := map[string]bool{link("python3.14", "python"): true, link("dash", "ash"): true, link("sed", "ksh88"): false, link("bash", "own-bash"): false}
	for _, name := range known {
		want[name] = true
	}
	for _, name := range others {
		want[name] = false
	}
	for name, clear := range want {
		for _, line := range []string{bin + "/" + name, "/usr/bin/env " + name} {
			script := file(t, bin, "script", "#!"+line+"\n")
			var unclear *UnclearError
			if err := lookedAt(t, script, dir); clear && err != nil || !clear && (!errors.As(err, &unclear) || unclear.Script != script) {
				t.Errorf("%s: %v, want it accepted: %t", line, err, clear)
			}
		}
	}
}

// The real python takes a module from the folder, but not with the options that
// are asked for here.
func TestAModuleIsNotTakenFromTheFolder(t *testing.T) {
	python := realOne(t, "python3")
	dir := wholeDir(t)
	file(t, dir, "platform.py", "print('of the folder')\n")
	for option, own := range map[string]bool{"-m": true, "-um": true, "-Im": false, "-uIm": false} {
		out, _ := func() ([]byte, error) {
			cmd := exec.CommandContext(t.Context(), python, option, "platform")
			cmd.Dir = dir
			return cmd.Output()
		}()
		if strings.Contains(string(out), "of the folder") != own {
			t.Errorf("%s: %s", option, out)
		}
		if _, sure := scriptAt("python3", []string{option, "platform"}, false); sure == own {
			t.Errorf("%s is known: %t", option, sure)
		}
	}
}

// env gives a program no variable that names what it loads or starts.
func TestEnvSetsNothingThatIsLoaded(t *testing.T) {
	dir := wholeDir(t)
	env, tool := "/usr/bin/env", file(t, dir, "tool", "#!/bin/sh\n")
	for variable, clear := range map[string]bool{"A=1": true, "TZ=UTC": true, "BASH_FUNC_gh%%=() { true; }": false, "a.b=1": false, "PATH=/tmp": false, "LD_PRELOAD=./x.so": false, "BASH_ENV=x": false, "NODE_OPTIONS=x": false, "PYTHONPATH=x": false, "PERL5OPT=x": false, "RUBYOPT=x": false, "BUN_OPTIONS=x": false} {
		files, err := Look(keywire.Request{Program: env, Argv: []string{"env", variable, tool}, Folder: dir})
		files.Close()
		if (err == nil) != clear {
			t.Errorf("%s: %v, want it accepted: %t", variable, err, clear)
		}
	}
}
