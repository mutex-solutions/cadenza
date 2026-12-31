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

// lookedAt is what Look says of a program that is started by its path.
func lookedAt(t *testing.T, program, dir string) error {
	t.Helper()
	files, err := Look(keywire.Request{Program: program, Argv: []string{filepath.Base(program)}, Folder: dir})
	files.Close()
	return err
}

// Only these options may stand in a first line: none of them changes what runs.
func TestAFirstLineMayCarryAFewOptionsOnly(t *testing.T) {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	allowed := map[string]string{"python": "uEIBOsP", "python3": "uEIBOsP", "python3.14": "uEIBOsP", "python3.14.1": "uEIBOsP", "perl": "wT", "perl5.42": "wT", "perl5.42.0": "wT"}
	for _, name := range []string{"sh", "bash", "dash", "ash", "ksh", "zsh"} {
		allowed[name] = "eux"
	}
	allowed["bash"] = "euxp"
	for _, name := range []string{"node", "ruby", "awk", "gawk", "sed", "make", "php", "fish", "csh", "mksh", "bash5", "sh.real", "python3.", "pythonw", "own-sh", "nft"} {
		allowed[name] = ""
	}
	for name, may := range allowed {
		var wrong []string
		try := func(option string, want bool) {
			by, _, ok := parseLine("/no/such/" + name + " " + option + "\n")
			if tab, _, also := parseLine("/no/such/" + name + "\t " + option); ok != want || also != ok || tab != by || ok && by != "/no/such/"+name {
				wrong = append(wrong, option)
			}
		}
		try("", true)
		for _, a := range letters {
			one := strings.ContainsRune(may, a)
			try("-"+string(a), one)
			for _, b := range letters {
				try("-"+string(a)+string(b), one && strings.ContainsRune(may, b))
			}
		}
		for _, option := range []string{"-", "--", "+e", "-e-", "--e", "-e -u", "-u x", "--posix", "--rcfile", "--init-file", "--eval", "--command", "--version", "-W-ignore", "e", "-e/x", "-e=x", "-é"} {
			try(option, false)
		}
		if len(wrong) > 0 {
			t.Errorf("%s: wrong about %d options, such as %q", name, len(wrong), wrong[:min(len(wrong), 5)])
		}
	}
}

// Real interpreters, those that this computer has: with each option that is
// accepted the script itself runs, wherever it lies, and no file that a part of
// its path would name.
func TestTheScriptThatIsLookedAtIsTheOneThatRuns(t *testing.T) {
	const shell, python = "echo looked\n", "print('looked')\n"
	for _, c := range []struct{ name, letters, body string }{
		{"sh", "eux", shell}, {"bash", "euxp", shell}, {"dash", "eux", shell}, {"ash", "eux", shell}, {"ksh", "eux", shell}, {"zsh", "eux", shell},
		{"python", "uEIBOsP", python}, {"python3", "uEIBOsP", python}, {"perl", "wT", "print \"looked\\n\";\n"},
		{"node", "", "console.log('looked')\n"}, {"ruby", "", "puts 'looked'\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			installed, err := exec.LookPath(c.name)
			if err != nil {
				t.Skipf("no %s in the PATH here: it wasn't tried", c.name)
			}
			if head, _ := os.ReadFile(installed); strings.HasPrefix(string(head), "#!") {
				t.Skipf("%s is a script that looks for %s, as pyenv and rbenv put there: it wasn't tried", installed, c.name)
			}
			runsItself(t, installed, c.letters, c.body)
		})
	}
}

// runsItself tries every letter as an option of an interpreter. Only these may
// be accepted, and body has to run then.
func runsItself(t *testing.T, installed, letters, body string) {
	t.Helper()
	dir := wholeDir(t)
	for _, name := range []string{"a", "b", "c d", "run"} {
		file(t, dir, name, "#!/bin/sh\necho other\n")
	}
	var scripts []string
	for _, name := range []string{"plain", "a b", "a;b", "a'b", `a"b`, "a$HOME", "a$(b)", "a`b`", "a|b", "a&b", "a\\b", "a\nb", "-c", "+c", "a=b", "a e/run"} {
		folder(t, dir, filepath.Dir(name))
		scripts = append(scripts, filepath.Join(dir, name))
	}
	accepted := 0
	try := func(line string, scripts ...string) {
		t.Helper()
		for _, script := range scripts {
			file(t, filepath.Dir(script), filepath.Base(script), "#!"+line+"\n"+body)
			if err := lookedAt(t, script, dir); err != nil {
				t.Errorf("%q in %q: %v", line, script, err)
				continue
			}
			accepted++
			cmd := exec.CommandContext(t.Context(), script)
			cmd.Env, cmd.Dir = []string{"PATH=" + dir + ":" + filepath.Dir(installed) + ":/usr/bin:/bin", "HOME=" + dir}, dir
			if out, err := cmd.Output(); err != nil || string(out) != "looked\n" {
				t.Errorf("%q in %q: %q, %v", line, script, out, err)
			}
		}
	}
	try(installed, scripts...)
	for _, a := range "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789" {
		if !strings.ContainsRune(letters, a) { // it isn't run: some make a script start itself for ever
			file(t, dir, "a b", "#!"+installed+" -"+string(a)+"\n"+body)
			if lookedAt(t, scripts[1], dir) == nil {
				t.Errorf("-%c was accepted", a)
			}
			continue
		}
		try(installed+" -"+string(a), scripts...)
		for _, b := range letters {
			try(installed+" -"+string(a)+string(b), scripts[1])
		}
	}
	if letters != "" {
		try(installed+" -"+letters, scripts...)
	}
	t.Logf("%s: %d accepted", installed, accepted)
}

// With -c a shell takes its next word for a line of its own, and the script itself
// doesn't run.
func TestAFirstLineThatTakesThePathForACommandIsRefused(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "a", "#!/bin/sh\necho other\n")
	for _, option := range []string{"-c", "-ec", "-cx", "-ce"} {
		script := file(t, dir, "a b", "#!/bin/sh "+option+"\necho looked\n")
		var unclear *UnclearError
		if err := lookedAt(t, script, dir); !errors.As(err, &unclear) || unclear.Script != script || unclear.Shut {
			out, _ := exec.CommandContext(t.Context(), script).Output()
			t.Errorf("sh %s was accepted (%v), and what ran says %q", option, err, out)
		}
	}
}

// What nothing is given through, and what only starts another program, is no
// interpreter either: not by its own name, not through a link, not found by env.
// Nor is a script.
func TestAnInterpreterStartsNothingElse(t *testing.T) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	try := func(name string, want bool) {
		t.Helper()
		for _, line := range []string{bin + "/" + name, "/usr/bin/env " + name} {
			script := file(t, bin, "script", "#!"+line+"\n")
			var unclear *UnclearError
			if err := lookedAt(t, script, dir); want && err != nil || !want && !errors.As(err, &unclear) {
				t.Errorf("%s: %v, want it accepted: %t", line, err, want)
			}
		}
	}
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	file(t, bin, "node", "fixture")
	link("node", "nodejs")
	try("node", true)
	try("nodejs", true)
	for _, name := range []string{"nice", "nohup", "timeout", "gtimeout", "genv", "ionice", "setsid", "stdbuf", "time", "xargs", "gxargs", "flock", "caffeinate", "chrt", "taskset", "unshare", "sudo", "doas", "busybox", "busybox.static", "toybox", "coreutils"} {
		file(t, bin, name, "fixture")
		link(name, "to-"+name)
		link("to-"+name, "far-"+name)
		try(name, false)
		if !isManyInOne.MatchString(name) { // such a link is the program that it is called
			try("to-"+name, false)
			try("far-"+name, false)
		}
	}
	link("busybox", "ash")
	try("ash", true)
	file(t, bin, "wrapper", "#!/bin/sh\n")
	link("wrapper", "to-wrapper")
	try("wrapper", false)
	try("to-wrapper", false)
}

// An option has to be one of both: of the name in the line and of the file that
// it leads to. perl reads -e quite unlike a shell.
func TestAnOptionCountsForTheFileBehindALink(t *testing.T) {
	dir := wholeDir(t)
	for _, name := range []string{"perl", "python3.14", "bash", "busybox", "other"} {
		file(t, dir, name, "fixture")
	}
	for i, c := range []struct {
		name, to, option string
		want             bool
	}{
		{"sh", "perl", "-e", false}, {"sh", "python3.14", "-x", false}, {"sh", "other", "-e", false}, {"own", "bash", "-e", false}, {"perl", "bash", "-w", false},
		{"sh", "bash", "-e", true}, {"python3", "python3.14", "-u", true}, {"sh", "busybox", "-eu", true}, {"own", "bash", "", false}, {"python", "python3.14", "", true}, {"sh", "perl", "", true},
	} {
		in := folder(t, dir, "in", string(rune('a'+i)))
		if err := os.Symlink(filepath.Join(dir, c.to), filepath.Join(in, c.name)); err != nil {
			t.Fatal(err)
		}
		script := file(t, in, "script", "#!"+in+"/"+c.name+" "+c.option+"\n")
		if err := lookedAt(t, script, dir); (err == nil) != c.want {
			t.Errorf("%s, a link to %s, with %q: %v, want it accepted: %t", c.name, c.to, c.option, err, c.want)
		}
	}
}

// What people and package managers write.
func TestUsualFirstLinesStayClear(t *testing.T) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	for _, name := range []string{"node", "python3", "bash", "perl", "ruby"} {
		file(t, bin, name, "fixture")
	}
	for _, line := range []string{
		"/bin/sh", " /bin/sh", "/bin/sh -e", "/bin/sh -eu", "/bin/bash", "/bin/bash -e", "/bin/bash -eux", "/bin/bash -pu",
		"/usr/bin/env node", "/usr/bin/env python3", "/usr/bin/env bash", "/usr/bin/env perl", "/usr/bin/env ruby",
		"BIN/python3", "BIN/python3 -u", "BIN/python3 -I", "BIN/python3 -sB", "BIN/python3 -E", "BIN/perl", "BIN/perl -w", "BIN/perl -wT", "BIN/perl -T", "BIN/ruby", "BIN/node",
	} {
		line = strings.Replace(line, "BIN", bin, 1)
		if shell, ok := strings.CutPrefix(line, "/bin/bash"); ok {
			if _, err := os.Stat("/bin/bash"); err != nil {
				line = bin + "/bash" + shell
			}
		}
		script := file(t, bin, "script", "#!"+line+"\n")
		files, err := Look(keywire.Request{Program: script, Argv: []string{"script"}, Folder: dir})
		if err != nil || !files.Same() || !slices.ContainsFunc(files, func(f File) bool { return f.By }) {
			t.Errorf("%s: %v", line, err)
		}
		files.Close()
	}
}

// awk takes the path of the script for its program, and watch gives it to a shell:
// neither runs the script. The refusal says how the one that is meant takes a file. Named by hand, awk is a program like any other.
func TestAProgramThatTakesThePathForAnotherThingIsNoInterpreter(t *testing.T) {
	dir := wholeDir(t)
	bin := folder(t, dir, "bin")
	for name, by := range map[string]string{"awk": "awk -f", "gawk": "gawk -f", "mawk": "mawk -f", "nawk": "nawk -f", "watch": "", "gawk-5.3.2": "gawk-5.3.2 -f", "sed": "sed -f", "make": "make -f", "expect": "expect", "own-tool": ""} {
		file(t, bin, name, "fixture")
		link := filepath.Join(bin, "to-"+name)
		if err := os.Symlink(name, link); err != nil {
			t.Fatal(err)
		}
		for line, says := range map[string]string{bin + "/" + name: by, link: "", "/usr/bin/env " + name: by, "/usr/bin/env to-" + name: ""} {
			script := file(t, bin, "script", "#!"+line+"\n")
			var unclear *UnclearError
			if err := lookedAt(t, script, dir); !errors.As(err, &unclear) || unclear.Script != script || unclear.By != says {
				t.Errorf("%s: %v", line, err)
			}
		}
		looked(t, keywire.Request{Program: filepath.Join(bin, name), Argv: []string{name, "-f", "script"}, Folder: bin})
	}
}

// perl starts what the first line of its script names, if that isn't perl: it is
// followed like the first line of a script that is started by its path.
func TestPerlStartsWhatTheFirstLineNames(t *testing.T) {
	dir := wholeDir(t)
	perl, other := file(t, dir, "perl", "fixture"), file(t, dir, "sh", "fixture")
	for first, c := range map[string]struct{ started, follows bool }{
		"#!" + perl + " -w": {started: true}, "#!perl": {started: true}, "#!/usr/bin/env perl": {started: true}, "print 1;": {started: true}, "": {started: true},
		"#!/bin/sh -- # -*- perl -*-": {started: true},
		"#!" + other:                  {started: true, follows: true}, " \t#!" + other: {started: true, follows: true}, ":#!" + other: {started: true, follows: true}, "\xef\xbb\xbf#!" + other: {started: true, follows: true},
		"#!/bin/sh -c": {}, " #!/bin/sh -c": {}, ":#!/bin/sh -c": {}, "\xef\xbb\xbf #!/bin/sh -c": {}, "#!/bin/sh -c\x00perl": {}, "#!/no/such/program": {}, "#!other": {},
		"\xff\xfe#\x00!\x00": {}, "\xfe\xff\x00#\x00!": {}, "#\x00!\x00/\x00": {},
	} {
		script := file(t, dir, "script", first+"\n")
		for _, words := range [][]string{{"script"}, {"-w", "script"}, {"-T", "-w", "script", "more"}} {
			files, err := Look(keywire.Request{Program: perl, Argv: append([]string{"perl"}, words...), Folder: dir})
			var unclear *UnclearError
			if c.started && err != nil || !c.started && (!errors.As(err, &unclear) || unclear.Script != script) {
				t.Errorf("%q, %q: %v, want it accepted: %t", first, words, err, c.started)
			}
			if follows := slices.ContainsFunc(files, func(f File) bool { return f.By && f.Path == other }); follows != c.follows {
				t.Errorf("%q, %q: what it names was remembered: %t", first, words, follows)
			}
			files.Close()
		}
	}
	file(t, dir, "script", "#!/bin/sh -c\n")
	for _, words := range [][]string{{"-e", "1", "script"}, {"-lane", "1", "script"}} { // the script is only read
		looked(t, keywire.Request{Program: perl, Argv: append([]string{"perl"}, words...), Folder: dir})
	}
}

// The real perl agrees with perlsLine about which first lines start another program.
func TestPerlsLineIsWhatPerlReads(t *testing.T) {
	perl, err := exec.LookPath("perl")
	if err != nil {
		t.Skip("no perl in the PATH here: it wasn't tried")
	}
	dir := wholeDir(t)
	other := file(t, dir, "other", "#!/bin/sh\necho other\n")
	for _, first := range []string{"#!" + other, " \t#!" + other, ":#!" + other, " :#!" + other, "\xef\xbb\xbf#!" + other, "\xef\xbb\xbf #!" + other, "#!" + other + " # perl", "# " + other, ""} {
		script := file(t, dir, "script", first+"\nprint \"looked\\n\";\n")
		_, another, ok := perlsLine(script)
		cmd := exec.CommandContext(t.Context(), perl, script)
		cmd.Env, cmd.Dir = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, dir
		out, err := cmd.Output()
		if err != nil || !ok || another != (string(out) == "other\n") {
			t.Errorf("%q: another %t, %t; perl says %q, %v", first, another, ok, out, err)
		}
	}
}
