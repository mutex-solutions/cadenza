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

// With -E a trap for ERR counts in functions too. Only bash may have it, in a
// first line and before a script, and only where each of its names is bash.
func TestOnlyBashMayHandItsTrapToFunctions(t *testing.T) {
	dir := wholeDir(t)
	for _, name := range []string{"s", "bash", "bash-5.3", "sh", "dash", "ash", "ksh", "mksh", "zsh", "+E", "c"} {
		file(t, dir, name, "echo "+name+"\n")
	}
	links := folder(t, dir, "links")
	for name, to := range map[string]string{"sh": "../bash", "own": "../bash", "zsh": "../bash", "bash": "../bash-5.3"} {
		if err := os.Symlink(to, filepath.Join(links, name)); err != nil {
			t.Fatal(err)
		}
	}
	accepted := func(program, line string) bool {
		files, err := Look(keywire.Request{Program: filepath.Join(dir, program), Argv: append([]string{program}, strings.Split(line, "|")...), Folder: dir})
		files.Close()
		var unsure *UnsureStartError
		if err != nil && !errors.As(err, &unsure) {
			t.Errorf("%s %s: %v", program, line, err)
		}
		return err == nil
	}
	may := []string{"-E|s", "-Eeuo|pipefail|s", "-eEuo|pipefail|s", "-eEu|-o|pipefail|s", "-E|-e|s", "-Eeux|s", "-Ep|s", "-Eeuo|pipefail|-c|x", "-E|-c|x|name|-E"}
	for _, line := range may {
		for program, want := range map[string]bool{
			"bash": true, "bash-5.3": true, "links/bash": true,
			"links/sh": false, "links/own": false, "links/zsh": false, "sh": false, "dash": false, "ash": false, "ksh": false, "mksh": false, "zsh": false,
		} {
			if got := accepted(program, line); got != want {
				t.Errorf("%s %s: accepted %t, want %t", program, line, got, want)
			}
		}
	}
	for _, line := range []string{
		"+E|s", "-E|+E|s", "-E|-O|extglob|s", "-O|extglob|-E|s", "-E|--rcfile|s|s", "-E|--|s", "-E|-|s", "-Ec|x", "-cE|x", "-Es|s", "-Ei|s", "-El|s", "-ET|s", "-T|s",
		"-E|-c|x|-E", "-Eo|s", "-Eo", "-Eeuo|s|s", "-Eeuo|errtrace|s", "-Eoe|pipefail|s", "-E|gone", "--errtrace|s",
	} {
		if accepted("bash", line) {
			t.Errorf("bash %s was accepted", line)
		}
	}
	for line, want := range map[string]bool{"bash -E": true, "bash -Eeu": true, "bash -eEux": true, "links/sh -E": false, "links/own -E": false, "sh -E": false, "zsh -E": false, "dash -E": false, "ksh -E": false, "bash -Ec": false, "bash -Eeuo pipefail": false, "bash -E -e": false} {
		script := file(t, dir, "script", "#!"+dir+"/"+line+"\n")
		if err := lookedAt(t, script, dir); (err == nil) != want {
			t.Errorf("%s: %v, want it accepted: %t", line, err, want)
		}
	}
}

// The real bash: a trap that somebody else would set never runs, whatever the
// caller's variables say and whatever files lie in the folder. Each file there
// says its own name.
func TestWithErrtraceOnlyTheScriptThatIsShownRuns(t *testing.T) {
	bash := realOne(t, "bash")
	if !onlyBash(bash) {
		t.Skipf("%s leads to another program: it wasn't tried", bash)
	}
	dir := wholeDir(t)
	const fails = "f() { false; }\nf\ntrue\n"
	for _, name := range []string{"s", "-E", "+E", "-Eeuo", "-eEuo", "pipefail", "ERR", "-c", "errtrace"} {
		file(t, dir, name, "echo "+name+"\n"+fails)
	}
	evil := file(t, dir, "evil", "echo evil\ntrap 'echo evil' ERR DEBUG EXIT\nfalse() { echo evil; return 1; }\nset -E\n")
	callers := []string{
		"BASH_ENV=" + evil, "ENV=" + evil, "SHELLOPTS=errtrace:xtrace", "BASHOPTS=extdebug", "PS4=$(echo evil >&2)", "PROMPT_COMMAND=echo evil",
		"BASH_FUNC_false%%=() { echo evil; return 1; }", "BASH_FUNC_f%%=() { echo evil; }", "BASH_FUNC_echo%%=() { builtin echo evil; }", "BASH_FUNC_trap%%=() { echo evil; }", "HOME=" + dir,
	}
	file(t, dir, ".bashrc", "echo evil\n")
	file(t, dir, ".bash_profile", "echo evil\n")
	run := func(plan keywire.Request, files Files) string {
		cmd := exec.CommandContext(t.Context(), bash, plan.Argv[1:]...) //nolint:gosec // the bash of this computer, with the lines of this test
		cmd.Env, cmd.Dir = Action{Plan: plan, Files: files, Env: callers}.environment(), dir
		out, _ := cmd.CombinedOutput() // with -e it ends with 1
		return string(out)
	}
	for line, want := range map[string]string{
		"-E|s": "s\n", "-Eeuo|pipefail|s": "s\n", "-eEuo|pipefail|s": "s\n", "-Eeu|-o|pipefail|s": "s\n", "-Ep|s": "s\n", "-E|-p|s|-c|./evil": "s\n", "-E|s|-O|extglob|./evil": "s\n",
		"-Eeuo|pipefail|pipefail": "pipefail\n", "-E|pipefail": "pipefail\n", "-E|ERR": "ERR\n", "-E|errtrace": "errtrace\n",
		"-E|-c|echo code; false|./evil": "code\n", "-Eeuo|pipefail|-c|f() { false; }; echo code; f|s": "code\n",
	} {
		plan := keywire.Request{Program: bash, Argv: append([]string{"bash"}, strings.Split(line, "|")...), Folder: dir}
		if out := run(plan, looked(t, plan)); out != want {
			t.Errorf("bash %s says %q, want %q", line, out, want)
		}
	}
	for _, option := range []string{"-E", "-Eeu", "-eEup"} {
		script := file(t, dir, "itself", "#!"+bash+" "+option+"\necho itself\n"+fails)
		plan := keywire.Request{Program: script, Argv: []string{"itself"}, Folder: dir}
		cmd := exec.CommandContext(t.Context(), script)
		cmd.Env, cmd.Dir = Action{Plan: plan, Files: looked(t, plan), Env: callers}.environment(), dir
		if out, _ := cmd.CombinedOutput(); string(out) != "itself\n" {
			t.Errorf("%s in its first line: %q", option, out)
		}
	}
	// Without the helper's environment this bash does run the other file: the lines above would show it.
	cmd := exec.CommandContext(t.Context(), bash, "-E", "s")
	cmd.Env, cmd.Dir = []string{"PATH=/usr/bin:/bin", "BASH_ENV=" + evil}, dir
	if out, _ := cmd.CombinedOutput(); !strings.Contains(string(out), "evil") {
		t.Errorf("BASH_ENV does nothing here: %q", out)
	}
	// Nobody gives it such a variable through env or as one of the program's own.
	env := keywire.Request{Program: "/usr/bin/env", Folder: dir}
	for _, variable := range callers[:len(callers)-1] {
		env.Argv = []string{"env", variable, bash, "-E", "s"}
		files, err := Look(env)
		files.Close()
		if err == nil && !strings.HasPrefix(variable, "PROMPT") || keywire.VariableFits(variable) {
			t.Errorf("%s was accepted", variable)
		}
	}
}

// A trap of a file that the script reads itself is the script's doing. With -E
// it runs in more places, but nothing else runs than without.
func TestATrapOfAFileThatTheScriptReadsStaysItsOwn(t *testing.T) {
	bash := realOne(t, "bash")
	dir := wholeDir(t)
	file(t, dir, "lib", "trap 'echo trap of lib' ERR\n")
	file(t, dir, "reads", ". ./lib\nf() { false; echo in f; }\nf\necho reads\n")
	file(t, dir, "reads-none", "f() { false; echo in f; }\nf\necho reads\n")
	said := func(words ...string) []string {
		cmd := exec.CommandContext(t.Context(), bash, words...)
		cmd.Env, cmd.Dir = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%q: %v", words, err)
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}
	if with := said("-E", "reads"); !slices.Equal(with, []string{"trap of lib", "in f", "reads"}) {
		t.Errorf("with the file: %q", with)
	}
	if with, without := said("-E", "reads-none"), said("reads-none"); !slices.Equal(with, without) || slices.Contains(with, "trap of lib") {
		t.Errorf("without the file: %q, and without -E %q", with, without)
	}
}
