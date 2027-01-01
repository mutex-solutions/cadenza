//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// advised is a command that is refused, what the agent hears to do instead, and
// that, with stand-ins for the programs.
type advised struct {
	refused []string
	says    string
	lines   string   // of the file "script", where the advice is to write one
	instead []string // the advice, word for word
	prints  string
}

// tryAdvice runs what each refusal advises: that is asked for as it stands, and
// it runs.
func tryAdvice(t *testing.T, tools map[string]string, cases []advised) {
	t.Helper()
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	t.Chdir(dir)
	f.env = []string{"PATH=" + dir + "/bin:/usr/bin:/bin", "PWD=" + dir}
	must(t, os.Mkdir("bin", 0o700))
	for name, body := range tools {
		must(t, os.WriteFile(name, []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // a stand-in in the test's own folder
	}
	if tools["bin/bun"] != "" {
		must(t, os.Symlink("bun", "bin/bunx"))
	}
	for _, c := range cases {
		got := run(3, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, c.refused)...)
		if !strings.Contains(got, "no key: unclear.") || !strings.Contains(got, c.says) || !strings.Contains(got, "Your human was not asked.") {
			t.Errorf("%q hears %q, want %q", c.refused, got, c.says)
		}
		f.Lock()
		if f.plan.ID != "" {
			t.Errorf("%q: somebody was asked", c.refused)
		}
		f.Unlock()
		if c.lines != "" {
			must(t, os.WriteFile("script", []byte(strings.ReplaceAll(c.lines, "BIN", filepath.Join(dir, "bin"))+"\n"), 0o600))
		}
		got = run(6, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, c.instead)...)
		f.Lock()
		if !strings.Contains(got, c.prints) || !slices.Equal(f.plan.Argv, c.instead) {
			t.Errorf("%q: the card shows %q, and it says %q, want %q", c.instead, f.plan.Argv, got, c.prints)
		}
		f.plan = w.Request{}
		f.Unlock()
	}
}

// Each refusal says something that works, and not what was refused already.
func TestKeyAdviceOfAnUnclearCommandWorks(t *testing.T) {
	const inScript = "put it into a script of its own and start that: sh SCRIPT"
	variable := func(name, value string) advised {
		return advised{
			refused: []string{"env", name + "=" + value, "tool"},
			says:    "env can't set " + name + " here: that variable can decide what a program loads or starts. Your human was not asked. Set it in a script of its own, with export " + name + "=VALUE, and start that: sh SCRIPT.",
			lines:   "export " + name + "=" + value + "\nexec BIN/tool", instead: []string{"sh", "script"}, prints: "tool with " + value,
		}
	}
	tryAdvice(t, map[string]string{
		"bin/tool":    `echo "tool with $GOFLAGS$PYTHONUNBUFFERED$CC$PATH"; exit 6`,
		"bin/node":    `echo "node $*"; exit 6`,
		"bin/python3": `echo "python3 $*"; exit 6`,
		"server":      "exit 9",
		"server ":     "exit 9",
	}, []advised{
		variable("GOFLAGS", "-mod=mod"), variable("PYTHONUNBUFFERED", "1"), variable("CC", "clang"), variable("PATH", "/no/such"),
		{refused: []string{"node", "server"}, says: "node may have a command of its own called server", lines: "exec BIN/node server", instead: []string{"sh", "script"}, prints: "node server"},
		{refused: []string{"node", "server", "--port", "1"}, says: "For the file write ./server.", instead: []string{"node", "./server", "--port", "1"}, prints: "node ./server --port 1"},
		{refused: []string{"node", "./server "}, says: "node may run another file than ./server : a link stands before a \"..\" in this path or in a link on its way, or it, or where a link leads, ends with a blank or a control character or isn't UTF-8. Your human was not asked. Name the script by a plain path.", instead: []string{"node", "./server"}, prints: "node ./server"},
		{refused: []string{"python3", "-m", "pytest", "-q"}, says: "Write -Im instead, as in python3 -Im NAME.", instead: []string{"python3", "-Im", "pytest", "-q"}, prints: "python3 -Im pytest -q"},
		{refused: []string{"python3", "-c", "1"}, says: "Write -Ic instead, as in python3 -Ic CODE.", instead: []string{"python3", "-Ic", "1"}, prints: "python3 -Ic 1"},
		{refused: []string{"python3", "-mvenv", "x"}, says: "Write -Im instead, as in python3 -Im NAME.", instead: []string{"python3", "-Im", "venv", "x"}, prints: "python3 -Im venv x"},
		{refused: []string{"python3", "-um", "pytest"}, says: "For a package of pip --user, which -I hides, " + inScript, lines: "exec BIN/python3 -um pytest", instead: []string{"sh", "script"}, prints: "python3 -um pytest"},
		{refused: []string{"python3", "-X", "dev", "server"}, says: "or put the command into a script of its own and start that", lines: "exec BIN/python3 -X dev server", instead: []string{"sh", "script"}, prints: "python3 -X dev server"},
	})
}

// bun and deno have commands of their own, and node takes options behind its
// code: in a script each of them works.
func TestKeyAdviceForCommandsOfAnInterpreterWorks(t *testing.T) {
	const inScript = "Put the command into a script of its own and start that: sh SCRIPT."
	own := func(line string) advised {
		words := strings.Fields(line)
		return advised{refused: words, says: "No key is given to " + words[0] + ", which may run another file than the one it is given. Your human was not asked. " + inScript, lines: "exec BIN/" + line, instead: []string{"sh", "script"}, prints: line}
	}
	tools := map[string]string{"there": "exit 9", "there.ts": "exit 9", "cowsay@1.2": "exit 9"}
	for _, name := range []string{"bun", "deno", "node", "perl", "Rscript", "fish", "lua"} {
		tools["bin/"+name] = `echo "${0##*/} $*"; exit 6`
	}
	cases := []advised{
		own("bun run dev"), own("bun ./there.ts"), own("bun x cowsay"), own("bun --version"), own("deno ./there.ts"), own("Rscript -e 1"), own("fish -c ls"), own("lua ./there"), own("deno run s.ts"), own("deno task dev"), own("deno eval 1"),
		own("bunx cowsay"), own("bunx cowsay@1.2"), own("bunx --bun vite"), own("bunx there"), own("bunx ./there"),
		{refused: []string{"node", "-p", "--run", "x"}, says: "--run can't stand where it does: node may take it for an option or a command of its own, and run something else. Your human was not asked. " + inScript, lines: "exec BIN/node -p --run x", instead: []string{"sh", "script"}, prints: "node -p --run x"},
		{refused: []string{"node", "-e", "1", "there"}, says: "there can't stand where it does: node", lines: "exec BIN/node -e 1 there", instead: []string{"sh", "script"}, prints: "node -e 1 there"},
		{refused: []string{"bash", "-c", "-i", "echo ran; exit 6"}, says: "-i can't stand where it does: bash", instead: []string{"bash", "-c", "echo ran; exit 6"}, prints: "ran"},
		{refused: []string{"perl", "-e", "1", "-I.", "-Mx"}, says: "-I. can't stand where it does: perl", lines: "exec BIN/perl -e 1 -I. -Mx", instead: []string{"sh", "script"}, prints: "perl -e 1 -I. -Mx"},
		{refused: []string{"env", "BUN_OPTIONS=--smol", "bun", "./there.ts"}, says: "env can't set BUN_OPTIONS here", lines: "export BUN_OPTIONS=--smol\nexec BIN/bun ./there.ts", instead: []string{"sh", "script"}, prints: "bun ./there.ts"},
	}
	tryAdvice(t, tools, cases)
}
