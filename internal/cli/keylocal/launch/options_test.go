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
		"bash":    {shell, []string{"s", "-euo|pipefail|s", "-e|-o|pipefail|s", "-p|s", "s|x"}},
		"zsh":     {shell, []string{"s", "-eu|s", "-o|pipefail|s"}},
		"dash":    {shell, []string{"s", "-eu|s", "-o|errexit|s"}},
		"python3": {"print('NAME')\n", []string{"s", "-u|s", "-B|-u|s", "-Es|s", "s|-c|x"}},
		"perl":    {"print \"NAME\\n\";\n", []string{"s", "-w|s", "-T|s", "s|-e|1"}},
		"ruby":    {"puts 'NAME'\n", []string{"s", "s|-e|1"}},
		"node":    {"console.log('NAME')\n", []string{"./s", "./s|-e|1"}},
		"lua":     {"print('NAME')\n", []string{"s"}},
		"tclsh":   {"puts NAME\n", []string{"s"}},
		"php":     {"NAME", []string{"s", "s|-r|1"}},
	} {
		t.Run(name, func(t *testing.T) {
			installed, err := exec.LookPath(name)
			if err != nil {
				t.Skipf("no %s in the PATH here: it wasn't tried", name)
			}
			dir := wholeDir(t)
			for _, own := range []string{"s", "x"} {
				file(t, dir, own, strings.ReplaceAll(c.body, "NAME", own))
			}
			for _, line := range c.lines {
				words := strings.Split(line, "|")
				at, sure := scriptAt(kind(installed), words)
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
		"bash":       {"-c x s;-lc x;-ec x;-euc x;-euo pipefail -c x;-o pipefail s;s;--version;", "-s s;-s +s s;+e s;-- s;- s;-O extglob s;--norc s;--rcfile x s;-o x s;-o;-ce x;gone;d;--such s;--such;-Z s;"},
		"dash":       {"-c x;s;-eu s", "-s +s s;-- s;- s"},
		"zsh":        {"-c x;-euo pipefail s", "-f s;-s +s s"},
		"python3.14": {"-c x s;-uc x;-Im x s;-PIm x;-uIm x;-u s;s;--version;--help", "-m x s;-um x;-Pm x;-I -m x;-- s;-W ignore s;-X dev s;-mx;--check-hash-based-pycs s s;d;gone;--such s;-;-J x s"},
		"perl5.42.0": {"-e x;-lane x;-ne x s;-w s;-T s;s", "-S s;-- s;-I x s;-Mx s;-x s;-s s;-E x;-ex;-d s;gone;d;--such"},
		"ruby3.4":    {"-e x;-ne x s;s", "-w s;-S s;-C d s;-E utf-8 s;-rset s;-- s;-x s"},
		"node-22":    {"-e x;-p x;-pe x;--eval x;--print x;./s;s.js", "s;run s;inspect s;--no-warnings ./s;--experimental-policy s ./s;-r fs ./s;--import x ./s;-- ./s;--eval=x;-c ./s"},
		"php8.3":     {"-r x;s", "-f s;-fs;-f -n s;-B x -F s;-S x;-n s;-- s"},
		"deno":       {"./s;s.js", "s;run s;eval x;run --ext=js test s;-A s"},
		"bun":        {"./s;s.js", "s;run s;--cwd d s;--cwd=d s;x s"},
		"pwsh":       {"-c x;s", "-File s;-File -NoProfile s;-wd d s;-Command x"},
		"tclsh8.6":   {"s", "-- s;-encoding utf-8 s;--version;--help"},
		"lua5.4":     {"s", "-e x s;-l x s;-- s;-i s"},
		"mksh":       {"-c x;s", "-s +s s;-eu s"},
		"fish":       {"-c x;s", "-C x s;--command=x"},
		"osascript":  {"-e x;s", "-l JavaScript s"},
		"csh":        {"-c x;s", "-b s;-f s"},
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
		"./s": true, "s": true, "-w|./s": true, "plain|./s": false, "plain": false, "plain|picture": false, "-e|1|./s": false, "-ne|1|picture": false,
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
	known := []string{"sh", "bash", "dash", "zsh", "ksh93", "python3", "python3.14", "perl", "perl5.42.0", "ruby", "ruby3.4", "node", "deno", "bun", "php", "lua5.4", "Rscript", "tclsh8.6", "osascript", "fish"}
	others := []string{"sed", "gsed", "make", "gmake", "awk", "gawk", "mawk", "watch", "expect", "jq", "nft", "own-tool", "find", "ssh", "git", "tsx", "nix-shell", "env2"}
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
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 in the PATH here: it wasn't tried")
	}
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
		if _, sure := scriptAt("python3", []string{option, "platform"}); sure == own {
			t.Errorf("%s is known: %t", option, sure)
		}
	}
}

// env gives a program no variable that names what it loads or starts.
func TestEnvSetsNothingThatIsLoaded(t *testing.T) {
	dir := wholeDir(t)
	env, tool := "/usr/bin/env", file(t, dir, "tool", "#!/bin/sh\n")
	for variable, clear := range map[string]bool{"A=1": true, "TZ=UTC": true, "BASH_FUNC_gh%%=() { true; }": false, "a.b=1": false, "PATH=/tmp": false, "LD_PRELOAD=./x.so": false, "BASH_ENV=x": false, "NODE_OPTIONS=x": false, "PYTHONPATH=x": false, "PERL5OPT=x": false, "RUBYOPT=x": false} {
		files, err := Look(keywire.Request{Program: env, Argv: []string{"env", variable, tool}, Folder: dir})
		files.Close()
		if (err == nil) != clear {
			t.Errorf("%s: %v, want it accepted: %t", variable, err, clear)
		}
	}
}
