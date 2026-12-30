//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What the first command starts is what was there when the person was asked:
// also what env finds for a script, and any file it is given.
func TestKeyRunsWhatThePersonWasAskedAbout(t *testing.T) {
	const other = "#!/bin/sh\nexit 9\n"
	for name, c := range map[string]struct {
		files  map[string]string
		argv   []string // of files in the folder, or a program of the system's
		change map[string]string
		code   int
	}{
		"sh laid beside a script":            {map[string]string{"tool": "#!/usr/bin/env sh\nexit 6\n"}, []string{"./tool"}, map[string]string{"sh": other}, 6},
		"sh laid beside a script it's given": {map[string]string{"tool": "#!/usr/bin/env sh\nexit 6\n"}, []string{"/bin/sh", "./tool"}, map[string]string{"sh": other}, 6},
		"a file without a first line":        {map[string]string{"plain": "exit 6\n"}, []string{"/bin/sh", "plain"}, map[string]string{"plain": "exit 9\n"}, 3},
		"a file that wasn't there":           {nil, []string{"/bin/sh", "later"}, map[string]string{"later": "exit 9\n"}, 3},
		"settings of the folder":             {map[string]string{"package.json": "{}"}, []string{"/bin/sh", "-c", "exit 6"}, map[string]string{"package.json": "{ }"}, 3},
		"settings written again, the same":   {map[string]string{"package.json": "{}"}, []string{"/bin/sh", "-c", "exit 6"}, map[string]string{"package.json": "{}"}, 6},
	} {
		t.Run(name, func(t *testing.T) {
			f, run, _ := newKeyRunner(t)
			dir := t.TempDir()
			t.Chdir(dir)
			put := func(files map[string]string) {
				for name, text := range files {
					// By another name first: a program that runs can't be written.
					must(t, os.WriteFile(filepath.Join(dir, "new"), []byte(text), 0o700)) //nolint:gosec // a program in the test's own folder
					must(t, os.Rename(filepath.Join(dir, "new"), filepath.Join(dir, name)))
				}
			}
			put(c.files)
			f.asked = func() { put(c.change) }
			got := run(c.code, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, c.argv)...)
			f.Lock()
			defer f.Unlock()
			if refused := c.code == 3; refused != strings.Contains(got, "no key: changed.") || refused != (len(f.starts) == 0) || !f.plan.Settings {
				t.Errorf("%q, %d starts, settings %t", got, len(f.starts), f.plan.Settings)
			}
		})
	}
}

// A script of which nobody can say what would run it is refused before the
// person is asked, and the agent hears which one.
func TestKeyAsksNothingForAnUnclearScript(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "tool")
	for _, line := range []string{"#!/no/such/program", "#!/usr/bin/env no-such-program", "#!/usr/bin/env -S PATH=/tmp sh"} {
		must(t, os.WriteFile(script, []byte(line+"\nexit 6\n"), 0o700)) //nolint:gosec // a program in the test's own folder
		got := run(3, "use", "TOKEN", "--why", "read", "--", script)
		if !strings.Contains(got, "no key: unclear.") || !strings.Contains(got, script) {
			t.Errorf("%s: %q", line, got)
		}
	}
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" {
		t.Error("somebody was asked")
	}
}

func TestKeyWithExplicitInterpreter(t *testing.T) {
	dir := t.TempDir()
	reader := filepath.Join(dir, "reader")
	must(t, os.WriteFile(reader, []byte("fixture"), 0o700)) //nolint:gosec // LookPath requires an executable file
	must(t, os.WriteFile(filepath.Join(dir, "script"), []byte("#!/usr/bin/env -S reader --quiet\n"), 0o600))
	run := func(plan w.Request) {
		files, err := launch.Look(plan)
		must(t, err)
		defer files.Close()
		if plan.Program != reader || !slices.Equal(plan.Argv, []string{reader, "script"}) || !files.Same() {
			t.Errorf("unexpected command: %q %q", plan.Program, plan.Argv)
		}
	}
	k, ok := parseKey([]string{"use", "JOB", "--why", "read", "--", reader, "script"}, dir)
	if !ok {
		t.Fatal("refused an explicit interpreter")
	}
	run(k.Plan)
}

// The person hears of settings only where the program reads some.
func TestKeyQuestionSaysWhoReadsSettings(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	for _, argv := range [][]string{{emptyProgram}, {"/bin/sh", "-c", ":"}} {
		run(0, slices.Concat([]string{"use", "TOKEN", "--why", "read", "--"}, argv)...)
		f.Lock()
		if want := argv[0] != emptyProgram; f.plan.Settings != want || f.plan.Method != w.Env {
			t.Errorf("%s: settings %t", argv[0], f.plan.Settings)
		}
		f.Unlock()
	}
}
