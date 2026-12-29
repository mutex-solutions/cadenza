package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// inBackground gives r the server.sh install-server.sh writes for a server
// without a service manager, and returns its path.
func inBackground(t *testing.T, r upgradeRun) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install-server.sh is for Linux and macOS")
	}
	conf := filepath.Join(r.u.home, "it's the settings")
	t.Setenv("CADENZA_CONFIG_DIR", conf)
	if err := os.MkdirAll(conf, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "env"), []byte("CADENZA_DATA_DIR='/srv/cadenza'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("../../install-server.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(text), "\nwrite_background() {")
	body, _, ok := strings.Cut(rest, "\n# wait_service")
	if !ok {
		t.Fatal("install-server.sh has no write_background")
	}
	script := "set -eu\nerr() { echo \"$1\" >&2; exit 1; }\n" + scriptParts(t, "has_background", "quoted") + "write_background() {" + body + "\n" +
		"BACKGROUND_MARK='" + strings.TrimSpace(backgroundMark) + "'\n" +
		"BINARY=cadenza-server install_dir=$1 env_file=$2/env background=$2/background\nwrite_background\n"
	if out, err := exec.CommandContext(t.Context(), "sh", "-c", script, "sh", filepath.Dir(r.u.exe), conf).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return filepath.Join(conf, "background", "server.sh")
}

// givesOnly checks that command finds want in what a program said, and that it
// finds something else when the program gives another folder, a word more, a
// second command or a second line. A test runs its own want, never the text it
// was given.
func givesOnly(t *testing.T, said, want string, command func(said string) string) {
	t.Helper()
	if got := command(said); got != want {
		t.Fatalf("it gives %s\nwant     %s\nin %s", got, want, said)
	}
	for _, wrong := range []string{strings.Replace(want, "/", "/elsewhere/", 1), want + " more", want + "; more", want + "\nmore"} {
		if command(strings.ReplaceAll(said, want, wrong)) == want {
			t.Errorf("the test does not notice %s", wrong)
		}
	}
}

// Without a service manager the server the installer started is restarted, and
// the upgrade is done once the new version answers. It is no Docker image
// either, although it may run in a container.
func TestServerUpgradeRestartsTheServerInTheBackground(t *testing.T) {
	r := installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
	script := inBackground(t, r)
	r.u.inDocker = true
	if err := runUpgrade(t.Context(), r.u, nil); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	ran := *r.ran
	if len(ran) == 0 || ran[len(ran)-1] != "sh "+script+" restart" {
		t.Errorf("ran %q", ran)
	}
	for _, want := range []string{"Restarted the server in the background: v0.3.0 is running.", `backup "$3"`} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, r.out)
		}
	}
	msg := r.u.notRunning("0.2.11", "0.3.0", false, errors.New("refused")).Error()
	for _, want := range []string{filepath.Join(filepath.Dir(script), "log"), "sh " + shellWord(script) + " stop", restartLine(script)} {
		if !strings.Contains(msg, want) {
			t.Errorf("the way back lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "systemctl") || strings.Contains(msg, "journalctl") {
		t.Errorf("the way back names a service that is not there:\n%s", msg)
	}
}

// A server this command did not start is not ended. It says that the old
// version still runs and gives the line that starts the new one.
func TestServerUpgradeNamesTheLineThatStartsTheServer(t *testing.T) {
	old := func(context.Context) (string, error) { return "0.2.11", nil }
	notRunning := func(_ context.Context, _ string, args ...string) error {
		if args[len(args)-1] == "restart" {
			t.Error("it restarted a server it did not start")
		}
		return errors.New("exit status 1")
	}
	t.Run("the installer's background server is stopped", func(t *testing.T) {
		r := installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
		script := inBackground(t, r)
		r.u.answering, r.u.run = old, notRunning
		if err := runUpgrade(t.Context(), r.u, nil); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"v0.2.11 still runs", "stop it first", "Restart cadenza-server to run v0.3.0.", restartLine(script)} {
			if !strings.Contains(r.out.String(), want) {
				t.Errorf("the output lacks %q:\n%s", want, r.out)
			}
		}
	})
	t.Run("installed without a service", func(t *testing.T) {
		r := installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
		script := inBackground(t, r)
		if err := os.RemoveAll(filepath.Dir(script)); err != nil {
			t.Fatal(err)
		}
		r.u.answering, r.u.run = old, notRunning
		if err := runUpgrade(t.Context(), r.u, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.out.String(), "v0.2.11 still runs") {
			t.Fatalf("it does not say what runs:\n%s", r.out)
		}
		line := "(set -a; . '" + r.u.home + `/it'\''s the settings/env'; set +a; exec '` + r.u.exe + "')"
		givesOnly(t, r.out.String(), line, func(said string) string {
			_, rest, _ := strings.Cut(said, "Start it with:\n  ")
			return strings.TrimSuffix(rest, "\n")
		})
		if err := os.WriteFile(r.u.exe, []byte("#!/bin/sh\necho \"runs on $CADENZA_DATA_DIR\"\n"), 0o700); err != nil { //nolint:gosec // a fake program
			t.Fatal(err)
		}
		out, err := exec.CommandContext(t.Context(), "sh", "-c", line).CombinedOutput()
		if err != nil || string(out) != "runs on /srv/cadenza\n" {
			t.Errorf("%s\ngives %v %q", line, err, out)
		}
	})
}
