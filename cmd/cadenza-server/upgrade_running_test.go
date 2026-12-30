package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// restarted restarts the service on goos after an update from old to 0.3.0,
// on a clock of its own, with a server that answers as answering says.
func restarted(t *testing.T, goos, old string, answering func(ctx context.Context) (string, error)) (string, error) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", "")
	conf := t.TempDir()
	t.Setenv("CADENZA_CONFIG_DIR", conf)
	if err := os.WriteFile(filepath.Join(conf, "env"), []byte("CADENZA_DATA_DIR='/srv/cadenza'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	exe := filepath.Join(home, "cadenza-server")
	file := serviceFile(goos, home)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(exe), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	var err error
	synctest.Test(t, func(t *testing.T) {
		u := upgrader{exe: exe, goos: goos, home: home, out: &out, answering: answering,
			run: func(context.Context, string, ...string) error { return nil }}
		err = u.restart(t.Context(), old, "0.3.0", false)
	})
	return out.String(), err
}

func TestServerUpgradeWaitsForTheNewVersionToAnswer(t *testing.T) {
	looks := 0
	out, err := restarted(t, "linux", "0.2.11", func(context.Context) (string, error) {
		looks++
		switch {
		case looks < 3:
			return "0.2.11", nil // the old server is still there
		case looks < 40:
			return "", errors.New("connection refused")
		}
		return "0.3.0", nil
	})
	if err != nil || looks != 40 || !strings.Contains(out, "v0.3.0 is running") {
		t.Fatalf("after %d looks: %v %q", looks, err, out)
	}
}

func TestServerUpgradeSaysWhenTheNewVersionDoesNotRun(t *testing.T) {
	refused := func(context.Context) (string, error) { return "", errors.New("connection refused") }
	for name, c := range map[string]struct {
		goos, old  string
		answering  func(context.Context) (string, error)
		want, lack []string
	}{
		"systemd": {"linux", "0.2.11", refused, []string{"connection refused", "cannot tell which version", "journalctl --user -u cadenza-server",
			"cadenza-server upgrade --version 0.2.11", "systemctl --user stop cadenza-server",
			" restore ", " --force", "systemctl --user start cadenza-server", goBackDoc}, nil},
		"launchd": {"darwin", "0.2.11", refused, []string{"Library/Logs/cadenza-server.log", "cadenza-server upgrade --version 0.2.11",
			"launchctl bootout gui/", "launchctl bootstrap gui/"}, []string{"systemctl", "journalctl"}},
		"the old version still answers": {"linux", "0.2.11", func(context.Context) (string, error) { return "0.2.11", nil },
			[]string{"0.2.11 answers instead"}, nil},
		"a newer version before needs no backup": {"linux", "0.4.0", refused, []string{"cadenza-server upgrade --version 0.4.0"}, []string{"restore"}},
		"a build that is no release":             {"linux", "dev", refused, []string{"journalctl"}, []string{"go back"}},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := restarted(t, c.goos, c.old, c.answering)
			if !strings.Contains(out, "Waiting up to 30 seconds for cadenza-server v0.3.0 to answer") {
				t.Errorf("no progress: %q", out)
			}
			if err == nil || strings.Contains(out, "is running") {
				t.Fatalf("it says that it runs: %v %q", err, out)
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("the error lacks %q:\n%v", w, err)
				}
			}
			for _, w := range c.lack {
				if strings.Contains(err.Error(), w) {
					t.Errorf("the error has %q:\n%v", w, err)
				}
			}
		})
	}
}

// Until the links are closed again nothing starts the server, and the program
// that can close them is kept before the old one replaces it.
func TestTheWayBackClosesLinksBeforeTheStart(t *testing.T) {
	for goos, c := range map[string]struct{ stop, start string }{
		"linux":  {"systemctl --user stop", "systemctl --user start"},
		"darwin": {"launchctl bootout", "launchctl bootstrap"},
	} {
		_, err := restarted(t, goos, "0.2.11", func(context.Context) (string, error) { return "", errors.New("refused") })
		msg, at := err.Error(), 0
		for _, step := range []string{"  cp '", "/cadenza-server-v0.3.0'\n", "upgrade --version 0.2.11", "opens again the links", c.stop,
			"open-links save", "restore", "open-links close", c.start, goBackDoc} {
			i := strings.Index(msg[at:], step)
			if i < 0 {
				t.Fatalf("%s: %q is not there or too early:\n%s", goos, step, msg)
			}
			at += i + len(step)
		}
		if n := strings.Count(msg, "cadenza-server-v0.3.0' '<full path for open-links.json>'"); n != 2 {
			t.Errorf("%s: the kept program runs in %d steps, not 2:\n%s", goos, n, msg)
		}
	}
}

// The way back restores the backup into the service's own data, whatever this
// shell or folder has for another server. The test's own copy of the command
// it names runs here with a stand-in for the server that only says what it was given.
func TestTheWayBackRestoresIntoTheInstalledServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the service is for Linux and macOS")
	}
	folder, other := t.TempDir(), t.TempDir()
	conf := filepath.Join(folder, "it's the settings")
	write := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(conf, "env"), "CADENZA_DATA_DIR='/srv/the service'\n", 0o600)
	write(filepath.Join(other, "data", "cadenza.db"), "", 0o600)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CADENZA_CONFIG_DIR", conf)
	t.Setenv("CADENZA_DATA_DIR", other)
	t.Setenv("CADENZA_DATABASE", "postgres://other")
	t.Setenv("CADENZA_S3_BUCKET", "other")
	t.Chdir(other)

	u := upgrader{exe: filepath.Join(t.TempDir(), "my bin", "cadenza-server"), goos: "linux", home: t.TempDir()}
	write(u.exe, "#!/bin/sh\necho \"$1|$3|$CADENZA_DATA_DIR|$CADENZA_DATABASE|$CADENZA_S3_BUCKET\"; [ -e data/cadenza.db ] && echo here\nexit 0\n", 0o700)
	command := `env -i HOME="$HOME" PATH="$PATH" sh -c 'cd "$HOME" && set -a && . "$1" && exec "$2" restore "$3" --force' sh '` +
		folder + `/it'\''s the settings/env' '` + u.exe + `' '<full path of the backup>'`
	// The command is all there is between the steps before and after it.
	givesOnly(t, u.notRunning("0.2.11", "0.3.0", false, errors.New("refused")).Error(), command, func(said string) string {
		_, rest, _ := strings.Cut(said, "'<full path for open-links.json>'\n  ")
		step, _, _ := strings.Cut(rest, "\n  env -i ")
		return step
	})
	out, err := exec.CommandContext(t.Context(), "sh", "-c", command).CombinedOutput()
	if err != nil || string(out) != "restore|--force|/srv/the service||\n" {
		t.Fatalf("%s\ngives %v %q", command, err, out)
	}

	// Without the settings there is no command that surely means this server.
	if err := os.Remove(filepath.Join(conf, "env")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if msg := u.notRunning("0.2.11", "0.3.0", false, errors.New("refused")).Error(); strings.Contains(msg, "--force") || !strings.Contains(msg, backupsDoc) || !strings.Contains(msg, goBackDoc) {
		t.Fatal(msg)
	}
}

// The server asked is the one the installer's settings name, at the port it
// saved, whatever this shell or folder has for another server.
func TestServiceVersionAsksTheInstalledServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/version" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `{"server":"0.3.0"}`)
	}))
	defer srv.Close()
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conf, data := t.TempDir(), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CADENZA_CONFIG_DIR", conf)
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	t.Setenv("CADENZA_ADDR", ":1")
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(conf, "env"), "CADENZA_DATA_DIR='"+data+"'\n")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := serviceVersion(ctx); err == nil || !strings.Contains(err.Error(), "no port yet") {
		t.Fatalf("before the first start: %v", err)
	}
	write(filepath.Join(data, "server.json"), `{"port": `+port+`}`)
	if v, err := serviceVersion(ctx); err != nil || v != "0.3.0" {
		t.Fatalf("%q %v", v, err)
	}
	srv.Close()
	if _, err := serviceVersion(ctx); err == nil {
		t.Fatal("a server that is gone still has a version")
	}
}

// The backup an upgrade asks for is of the server it upgrades, whatever this
// shell has for another one, also when it names that one's settings. The
// test's own copy of the command runs here on a stand-in, with a real file name in it.
func TestTheBackupHintNamesTheInstalledServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the service is for Linux and macOS")
	}
	for _, goos := range []string{"linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			r := installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
			write := func(path, text string, mode os.FileMode) string {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), mode); err != nil {
					t.Fatal(err)
				}
				return path
			}
			other := t.TempDir()
			write(filepath.Join(other, "env"), "CADENZA_DATA_DIR='/srv/other'\n", 0o600)
			t.Setenv("CADENZA_CONFIG_DIR", other)
			t.Setenv("CADENZA_DATA_DIR", "/srv/other")
			t.Setenv("CADENZA_DATABASE", "postgres://other")
			if got := r.u.backupCommand(); got != "cadenza-server backup <file>" {
				t.Fatalf("for a server started by hand: %q", got)
			}
			folder := t.TempDir()
			settings := write(filepath.Join(folder, "100% it's <b> & &amp; c", "env"), "CADENZA_DATA_DIR='/srv/the service'\n", 0o600)
			write(serviceFile(goos, r.u.home), serviceText(t, goos, settings, r.u.exe), 0o600)
			r.u.goos = goos
			from := map[string]string{"linux": `"$HOME"`, "darwin": "/"}[goos]
			command := `env -i HOME="$HOME" PATH="$PATH" sh -c 'cd ` + from + ` && set -a && . "$1" && exec "$2" backup "$3"' sh '` +
				folder + `/100% it'\''s <b> & &amp; c/env' '` + r.u.exe + `' '<full path for the backup>'`
			givesOnly(t, r.u.backupCommand(), command, func(said string) string { return said })
			if goos == "linux" { // the stand-in release is for Linux
				if err := runUpgrade(t.Context(), r.u, nil); err != nil || !strings.Contains(r.out.String(), "if you have not: "+command+" (") {
					t.Fatalf("%v: the upgrade doesn't name %s:\n%s", err, command, r.out)
				}
			}
			t.Setenv("PATH", filepath.Dir(r.u.exe)+string(os.PathListSeparator)+os.Getenv("PATH"))
			command = strings.Replace(command, "<full path for the backup>", "/backups/server", 1)
			write(r.u.exe, "#!/bin/sh\necho \"$1|$2|$CADENZA_DATA_DIR|$CADENZA_DATABASE\"\n", 0o700)
			out, err := exec.CommandContext(t.Context(), "sh", "-c", command).CombinedOutput()
			if err != nil || string(out) != "backup|/backups/server|/srv/the service|\n" {
				t.Fatalf("%s\ngives %v %q", command, err, out)
			}
		})
	}
}

// serviceText is the service file install-server.sh writes, as far as an
// upgrade reads it.
func serviceText(t *testing.T, goos, settings, exe string) string {
	t.Helper()
	script, err := os.ReadFile("../../install-server.sh")
	if err != nil {
		t.Fatal(err)
	}
	from, to := "EnvironmentFile=", "\nRestart="
	if goos == "darwin" {
		from, to = "    <string>set -a;", "\n  </array>"
	}
	_, rest, _ := strings.Cut(string(script), from)
	text, _, ok := strings.Cut(rest, to)
	if !ok {
		t.Fatalf("install-server.sh has no %q", from)
	}
	unit := func(s string) string { return strings.ReplaceAll(s, "%", "%%") }
	plist := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	return "x\n" + from + strings.NewReplacer(`$(unit_text "$env_file")`, unit(settings), `$(unit_text "$install_dir/$BINARY")`, unit(exe),
		`$(plist_text "$env_file")`, plist(settings), `$(plist_text "$install_dir/$BINARY")`, plist(exe), `\$`, "$").Replace(text) + to + "\n"
}
