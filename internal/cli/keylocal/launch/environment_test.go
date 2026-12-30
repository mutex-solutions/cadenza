//go:build linux || darwin

package launch

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// ran is what a program prints that is started as the helper starts it.
func ran(t *testing.T, caller []string, plan keywire.Request) (string, int) {
	t.Helper()
	plan.Method, plan.Fields = keywire.Env, []keywire.Field{{Name: "TOKEN"}}
	if plan.Folder == "" {
		plan.Folder = "/"
	}
	var out bytes.Buffer
	a := Action{Plan: plan, Env: caller, Values: [][]byte{[]byte("testsecret")}, In: strings.NewReader(""), Out: &out, Err: io.Discard, Ready: func() bool { return true }, Running: func() {}}
	code := a.Run().Code
	return out.String(), code
}

// file writes a script others can run.
func file(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil { //nolint:gosec // a program, to be run
		t.Fatal(err)
	}
	return path
}

func TestAProgramGetsAFewVariablesOnly(t *testing.T) {
	caller := []string{
		"PATH=/tmp/agent", "HOME=/tmp/agent", "USER=agent", "SECRET=1", "TOKEN=old", "LD_PRELOAD=/tmp/agent/x.so", "NODE_OPTIONS=--require /tmp/agent/x.js",
		"BASH_ENV=/tmp/agent/x.sh", "TERM=xterm-256color", "LANG=de_DE.UTF-8", "LC_TIME=C", "LC_ALL=/tmp/agent", "TZ=Asia/Ho_Chi_Minh", "TMPDIR=/tmp/own", "XDG_RUNTIME_DIR=/tmp/agent",
	}
	out, code := ran(t, caller, keywire.Request{Program: "/usr/bin/env", Argv: []string{"env"}, Vars: []string{"HTTPS_PROXY=http://proxy.example:3128", "TZ=UTC"}})
	if code != 0 {
		t.Fatal("exit", code)
	}
	got := map[string]string{}
	for line := range strings.Lines(out) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		got[name] = value
	}
	want := map[string]string{"TOKEN": "..........", "TERM": "xterm-256color", "LANG": "de_DE.UTF-8", "LC_TIME": "C", "TZ": "UTC", "TMPDIR": "/tmp/own", "HTTPS_PROXY": "http://proxy.example:3128"}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s is %q, want %q", name, got[name], value)
		}
	}
	for name, value := range got {
		if _, ok := want[name]; !ok && !slices.Contains([]string{"PATH", "HOME", "USER"}, name) || strings.Contains(value, "agent") {
			t.Errorf("the program got %s=%s", name, value)
		}
	}
}

func TestTheCallersPathFindsNoOtherProgram(t *testing.T) {
	dir, own := t.TempDir(), t.TempDir()
	file(t, dir, "uname", "#!/bin/sh\necho false\n")
	if out, _ := ran(t, []string{"PATH=" + dir}, keywire.Request{Program: "/bin/sh", Argv: []string{"sh", "-c", "uname"}}); out == "" || strings.Contains(out, "false") {
		t.Errorf("found %q", out)
	}
	// A program finds what lies beside it.
	file(t, own, "beside", "#!/bin/sh\necho found\n")
	main := file(t, own, "main", "#!/bin/sh\nexec beside\n")
	if out, _ := ran(t, nil, keywire.Request{Program: main, Argv: []string{"main"}}); out != "found\n" {
		t.Errorf("beside it: %q", out)
	}
}

func TestAShellReadsNoFileOfTheCallers(t *testing.T) {
	start := file(t, t.TempDir(), "start", "echo false\n")
	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("no bash here")
	}
	if out, _ := ran(t, []string{"BASH_ENV=" + start, "ENV=" + start}, keywire.Request{Program: "/bin/bash", Argv: []string{"bash", "-c", "echo true"}}); out != "true\n" {
		t.Errorf("said %q", out)
	}
}

func TestCarriedValuesLeadToNoFile(t *testing.T) {
	for _, v := range []string{"TZ=/tmp/zone", "TZ=:/tmp/zone", "TZ=../../tmp/zone", "LANG=../../tmp/x", "LC_ALL=a/b", "TERM=/tmp/x", "TMPDIR=here", "TMPDIR=/tmp/\n", "LC_=C", "XDG_RUNTIME_DIR=/run/user/", "USER=a/b", "LANG=\xff", "PATH=/bin"} {
		if got := Carried([]string{v}); len(got) != 0 {
			t.Errorf("carried %q", got)
		}
	}
	keep := []string{"TZ=CET-1CEST,M3.5.0,M10.5.0/3", "TZ=:Europe/Berlin", "LC_ALL=C.UTF-8", "TERM=screen.xterm-256color", "TMPDIR=/tmp/a b", "HOME=/home/mai", runtimeFolder("XDG_RUNTIME_DIR=")}
	if got := Carried(keep); !slices.Equal(got, keep) {
		t.Errorf("kept %q of %q", got, keep)
	}
}

func runtimeFolder(name string) string { return name + runtimeDir() }

// Owners can't be made up in a test, so the walk is asked with made-up ones.
func TestOnlySystemLooksAtEveryStep(t *testing.T) {
	links := map[string]string{"/bin": "usr/bin", "/usr/bin/tool": "../lib/tool/run", "/usr/bin/mine": "/home/mai/run", "/usr/loop": "loop", "/usr/bin/up": "../../../usr/bin/gh"}
	open := []string{"/home/mai", "/opt/open"}
	entry := func(path string) (string, bool) { return links[path], !slices.Contains(open, path) }
	for path, want := range map[string]bool{
		"/usr/bin/gh": true, "/bin/gh": true, "/usr/bin/tool": true, "/usr/bin/up": true, "/usr/bin/mine": false, "/home/mai/run": false,
		"/opt/open/closed/run": false, "/usr/loop": false, "gh": false, "/opt/open/../../usr/bin/gh": false,
	} {
		if got := systemPath(path, entry); got != want {
			t.Errorf("%s: %t, want %t", path, got, want)
		}
	}
}

func TestOnlySystemOnThisComputer(t *testing.T) {
	dir := t.TempDir()
	mine := file(t, dir, "gh", "#!/bin/sh\n")
	link := filepath.Join(dir, "sh")
	if err := os.Symlink("/bin/sh", link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{mine, link, dir, "/tmp", "/no/such/file"} {
		if OnlySystem(path) {
			t.Errorf("%s counts as the system's", path)
		}
	}
	// Nobody may write to it nor to a folder above it, but it is this user's.
	if OnlySystem("/proc/self/status") {
		t.Error("a file of this user's counts as the system's")
	}
	if want := os.Geteuid() != 0 && realOwners(); OnlySystem("/bin/sh") != want {
		t.Errorf("/bin/sh: want %t", want)
	}
}
