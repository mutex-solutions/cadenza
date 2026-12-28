//go:build unix

package control

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// aSystem is a folder that looks like an installed Linux with systemd. The
// script puts its files in there; the commands that change more than files are
// only printed.
type aSystem struct {
	root, tools, program string
}

func newSystem(t *testing.T, release string) aSystem {
	t.Helper()
	s := aSystem{root: filepath.Join(t.TempDir(), "a root"), tools: t.TempDir(), program: filepath.Join(t.TempDir(), "built")}
	s.write(t, filepath.Join(s.root, "etc/os-release"), release, 0o644)
	s.write(t, filepath.Join(s.root, "run/systemd/system/empty"), "", 0o644)
	s.write(t, s.program, "version 1", 0o755)
	s.tool(t, "uname", "echo Linux")
	s.tool(t, "systemctl", `[ "$*" = --version ] && echo "systemd 257 (257.1)" || { echo "systemctl really ran: $*"; exit 9; }`)
	// Two people live here: lan, 1000, and khanh, 1001.
	s.tool(t, "id", `case "$*" in "-u lan" | "-nu 1000") echo lan ;; "-u khanh") echo 1001 ;; *) exit 1 ;; esac`)
	return s
}

func (s aSystem) write(t *testing.T, file, body string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec // as on a system
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func (s aSystem) tool(t *testing.T, name, script string) {
	t.Helper()
	s.write(t, filepath.Join(s.tools, name), "#!/bin/sh\n"+script+"\n", 0o755)
}

func (s aSystem) install(args ...string) (said string, ok bool) {
	cmd := exec.Command("sh", append([]string{packaging + "linux/install.sh"}, args...)...) //nolint:gosec,noctx // the script under test
	cmd.Env = []string{"PATH=" + s.tools + ":/usr/bin:/bin", "DESTDIR=" + s.root, "PROGRAM=" + s.program}
	b, err := cmd.CombinedOutput()
	return string(b), err == nil
}

// files are the helper's files and their modes; nothing else may be there.
func (s aSystem) files(t *testing.T) (out []string) {
	t.Helper()
	err := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		about, err := d.Info()
		if rel := strings.TrimPrefix(path, s.root); rel != "/etc/os-release" && rel != "/run/systemd/system/empty" {
			out = append(out, rel+" "+about.Mode().String())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func ran(said string) (out []string) {
	for line := range strings.Lines(said) {
		if cmd, ok := strings.CutPrefix(strings.TrimSpace(line), "not run: "); ok {
			out = append(out, cmd)
		}
	}
	return out
}

const debian = "ID=debian\n"

var steps = []string{
	"systemd-sysusers cadenza-keyhelper.conf", "systemctl daemon-reload", "systemd-tmpfiles --create cadenza-keyhelper.conf",
	"/usr/bin/cadenza-keyhelper allow lan", toDisk,
}

// toDisk comes before the script says that it is done: a power cut a moment
// later left empty files.
const toDisk = "sync -f /usr/bin /etc /var/lib"

func TestInstallScript(t *testing.T) {
	s := newSystem(t, debian)
	want := []string{
		"/usr/bin/cadenza-keyhelper -rwxr-xr-x",
		"/usr/lib/systemd/system/cadenza-keyhelper-recheck.path -rw-r--r--", "/usr/lib/systemd/system/cadenza-keyhelper-recheck.service -rw-r--r--",
		"/usr/lib/systemd/system/cadenza-keyhelper.service -rw-r--r--", "/usr/lib/systemd/system/cadenza-keyhelper.socket -rw-r--r--",
		"/usr/lib/sysusers.d/cadenza-keyhelper.conf -rw-r--r--", "/usr/lib/tmpfiles.d/cadenza-keyhelper.conf -rw-r--r--",
	}
	said, ok := s.install("lan")
	if !ok || !slices.Equal(s.files(t), want) || !slices.Equal(ran(said), steps) {
		t.Fatalf("installed %t, %q, ran %q:\n%s", ok, s.files(t), ran(said), said)
	}
	// It says every place before it does anything.
	before, _, _ := strings.Cut(said, "not run: ")
	for _, file := range want {
		if name := filepath.Base(strings.Fields(file)[0]); !strings.Contains(before, name) {
			t.Errorf("it doesn't say that it puts %s there:\n%s", name, before)
		}
	}
	// The folder allow writes in, and what a restart of the computer does. No
	// key can be in use yet.
	if !strings.Contains(before, "/etc/systemd/system/cadenza-keyhelper.socket.d") || !strings.Contains(before, "After a restart the first program that asks starts it again.") || strings.Contains(before, "key in use") {
		t.Errorf("it doesn't say what allow does:\n%s", before)
	}
	if !strings.HasSuffix(said, "Next: lan runs cadenza key pair\n") {
		t.Errorf("no next step:\n%s", said)
	}
}

// Again, with a newer program and no user named: the one it lets in stays.
func TestInstallScriptUpdates(t *testing.T) {
	s := newSystem(t, debian)
	s.write(t, filepath.Join(s.root, "usr/bin/cadenza-keyhelper"), "version 1", 0o755)
	s.write(t, filepath.Join(s.root, "etc/cadenza-keyhelper/allowed-user"), "1000\n", 0o644)
	s.write(t, s.program, "version 2", 0o755)
	if said, ok := s.install("khanh"); ok || !strings.Contains(said, "sudo cadenza-keyhelper reset, then sudo cadenza-keyhelper allow khanh") || len(ran(said)) != 0 {
		t.Errorf("an update for somebody else: %t\n%s", ok, said)
	}
	said, ok := s.install()
	got, _ := os.ReadFile(filepath.Join(s.root, "usr/bin/cadenza-keyhelper"))
	if !ok || string(got) != "version 2" || !slices.Equal(ran(said), steps) || strings.Contains(said, "Next:") || !strings.Contains(said, "It keeps the account") || !strings.Contains(said, "A key in use ends.") {
		t.Errorf("updated %t to %q, ran %q:\n%s", ok, got, ran(said), said)
	}
}

func TestInstallScriptRemoves(t *testing.T) {
	s := newSystem(t, debian)
	if said, ok := s.install("lan"); !ok {
		t.Fatal(said)
	}
	s.write(t, filepath.Join(s.root, "var/lib/cadenza-keyhelper/identity.key"), "x", 0o600)
	s.write(t, filepath.Join(s.root, "etc/systemd/system/cadenza-keyhelper.socket.d/allowed-user.conf"), "x", 0o644)
	s.write(t, filepath.Join(s.root, "usr/bin/cadenza-keyhelper.new"), "half", 0o755) // an installation that broke off
	started := filepath.Join(s.root, "etc/systemd/system/sockets.target.wants/cadenza-keyhelper.socket")
	socket := filepath.Join(s.root, "usr/lib/systemd/system/cadenza-keyhelper.socket")
	for i, c := range []struct { // one after another: each finds what the one before left
		about string
		first []string
	}{
		{"installed", []string{"/usr/bin/cadenza-keyhelper remove"}},
		{"nothing there", nil}, // and no word about units that aren't there
		{"no program, one socket", []string{"systemctl disable --now cadenza-keyhelper.socket"}},
	} {
		s.write(t, started, "x", 0o644)
		if i == 2 {
			s.write(t, socket, "x", 0o644)
		}
		said, ok := s.install("remove")
		if !ok || len(s.files(t)) != 0 || !slices.Equal(ran(said), append(c.first, "systemctl daemon-reload", "userdel cadenza-keyhelper", toDisk)) {
			t.Errorf("%s: removed %t, left %q:\n%s", c.about, ok, s.files(t), said)
		}
	}
}

func TestInstallScriptRefuses(t *testing.T) {
	for about, c := range map[string]struct {
		release string
		change  func(s aSystem)
		args    []string
		want    string
	}{
		"a system it doesn't know": {"ID=nixos\n", nil, []string{"lan"}, "not 'nixos'"},
		"no name of a system":      {"", nil, []string{"lan"}, "not ''"},
		"a Mac":                    {debian, func(s aSystem) { s.tool(t, "uname", "echo Darwin") }, []string{"lan"}, "not Darwin"},
		"no systemd":               {debian, func(s aSystem) { _ = os.RemoveAll(filepath.Join(s.root, "run")) }, []string{"lan"}, "wasn't started with systemd"},
		"an old systemd":           {debian, func(s aSystem) { s.tool(t, "systemctl", "echo 'systemd 247 (247.3)'") }, []string{"lan"}, "this is '247'"},
		"no user":                  {debian, nil, nil, "whose programs"},
		"root":                     {debian, nil, []string{"root"}, "whose programs"},
		"an unknown user":          {debian, nil, []string{"minh"}, "no user minh"},
		"no program":               {debian, func(s aSystem) { _ = os.Remove(s.program) }, []string{"lan"}, "no program at"},
		"an option":                {debian, nil, []string{"--help"}, "usage:"},
		"two words":                {debian, nil, []string{"lan", "remove"}, "usage:"},
	} {
		s := newSystem(t, c.release)
		if c.change != nil {
			c.change(s)
		}
		if said, ok := s.install(c.args...); ok || !strings.Contains(said, c.want) || len(s.files(t)) != 0 || len(ran(said)) != 0 {
			t.Errorf("%s: %t, %q, files %q", about, ok, said, s.files(t))
		}
	}
	for _, release := range []string{"ID=arch\n", "ID=omarchy\nID_LIKE=arch\n", "ID=ubuntu\nID_LIKE=debian\n", "ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n"} {
		if said, ok := newSystem(t, release).install("lan"); !ok {
			t.Errorf("%q: %s", release, said)
		}
	}
}
