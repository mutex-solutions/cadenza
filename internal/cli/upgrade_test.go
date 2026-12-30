package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// release is a fake releases page with one release, 0.2.0, for linux/amd64.
type release struct {
	srv      *httptest.Server
	archive  []byte
	checksum string
}

func newRelease(t *testing.T, program string) *release {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "cadenza", Mode: 0o755, Size: int64(len(program)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, werr := tw.Write([]byte(program))
	if err := errors.Join(werr, tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(buf.Bytes())
	r := &release{archive: buf.Bytes(), checksum: hex.EncodeToString(s[:])}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/latest":
			http.Redirect(w, req, "/tag/v0.2.0", http.StatusFound)
		case "/download/v0.2.0/checksums.txt":
			io.WriteString(w, r.checksum+"  cadenza_linux_amd64.tar.gz\n")
		case "/download/v0.2.0/cadenza_linux_amd64.tar.gz":
			w.Write(r.archive)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// upgradeApp is a CLI at version 0.1.8 installed at exe, upgrading from rel.
func upgradeApp(rel *release, exe string, stdout, stderr io.Writer) *App {
	return &App{JSON: true, Stdout: stdout, Stderr: stderr, Getenv: func(string) string { return "" }, ConfigDir: filepath.Dir(exe),
		Version: "0.1.8", Self: Self{Releases: selfupdate.Source{HTTP: rel.srv.Client(), BaseURL: rel.srv.URL},
			Executable: func() (string, error) { return exe, nil }, GOOS: "linux", GOARCH: "amd64",
			Probe: func(_ context.Context, p string) (string, error) {
				b, err := os.ReadFile(p)
				return strings.TrimPrefix(string(b), "cadenza "), err
			}}}
}

func fakeInstall(t *testing.T) string {
	exe := filepath.Join(t.TempDir(), "bin", "cadenza")
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("cadenza 0.1.8"), 0o700); err != nil { //nolint:gosec // a fake program
		t.Fatal(err)
	}
	return exe
}

func runUpgrade(t *testing.T, rel *release, exe string, args ...string) (map[string]any, map[string]string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := upgradeApp(rel, exe, &out, &errb).Run(append([]string{"upgrade"}, args...))
	var o map[string]any
	var e map[string]string
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &o); err != nil {
			t.Fatalf("stdout is not JSON: %q", out.String())
		}
	}
	if errb.Len() > 0 {
		if err := json.Unmarshal(errb.Bytes(), &e); err != nil {
			t.Fatalf("stderr is not JSON: %q", errb.String())
		}
	}
	return o, e, code
}

func TestUpgradeReplacesTheBinary(t *testing.T) {
	rel := newRelease(t, "cadenza 0.2.0")
	exe := fakeInstall(t)
	o, _, code := runUpgrade(t, rel, exe, "--check")
	if code != 0 || o["latest"] != "0.2.0" || o["update_available"] != true || o["upgraded"] != false {
		t.Fatalf("--check: %d %v", code, o)
	}
	if b, _ := os.ReadFile(exe); string(b) != "cadenza 0.1.8" {
		t.Fatal("--check must not change anything")
	}
	o, e, code := runUpgrade(t, rel, exe)
	if code != 0 || o["upgraded"] != true || o["cadenza"] != "0.2.0" || o["from"] != "0.1.8" {
		t.Fatalf("upgrade: %d %v %v", code, o, e)
	}
	if b, _ := os.ReadFile(exe); string(b) != "cadenza 0.2.0" {
		t.Fatalf("binary: %q", b)
	}
}

// What an upgrade that was killed left beside the program goes with the next
// one, also when there is nothing newer to install; --check changes nothing.
func TestUpgradeRemovesWhatAKilledOneLeft(t *testing.T) {
	for _, version := range []string{"0.1.8", "0.2.0"} {
		rel := newRelease(t, "cadenza 0.2.0")
		exe := fakeInstall(t)
		left := filepath.Join(filepath.Dir(exe), ".cadenza-new-123456")
		must(t, os.WriteFile(left, []byte("half a cadenza"), 0o600))
		old := time.Now().Add(-time.Hour)
		must(t, os.Chtimes(left, old, old))
		if _, e, code := runUpgrade(t, rel, exe, "--check", "--version", version); code != 0 {
			t.Fatalf("--check of %s: %d %v", version, code, e)
		}
		if _, err := os.Stat(left); err != nil {
			t.Errorf("--check of %s: %v", version, err)
		}
		if _, e, code := runUpgrade(t, rel, exe, "--version", version); code != 0 {
			t.Fatalf("upgrade to %s: %d %v", version, code, e)
		}
		if _, err := os.Stat(left); !os.IsNotExist(err) {
			t.Errorf("the upgrade to %s kept %s: %v", version, left, err)
		}
	}
}

func TestUpgradeNeverDowngrades(t *testing.T) {
	rel := newRelease(t, "cadenza 0.2.0")
	for _, args := range [][]string{{"upgrade", "--check"}, {"upgrade"}, {"upgrade", "--version", "v0.2.0"}} {
		exe := fakeInstall(t)
		if err := os.WriteFile(exe, []byte("cadenza v0.2.1"), 0o600); err != nil {
			t.Fatal(err)
		}
		var out, errs bytes.Buffer
		a := upgradeApp(rel, exe, &out, &errs)
		a.Version = "v0.2.1"
		code := a.Run(args)
		var result map[string]any
		if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result["update_available"] != false || result["upgraded"] != false {
			t.Errorf("%v: %d %s %s", args, code, out.String(), errs.String())
		}
		if b, err := os.ReadFile(exe); err != nil || string(b) != "cadenza v0.2.1" {
			t.Errorf("%v replaced the running CLI: %v", args, err)
		}
	}
}

// An upgrade that installs nothing says why, to agents and to people, and how
// to get an older release anyway.
func TestUpgradeSaysWhyItInstallsNothing(t *testing.T) {
	rel := newRelease(t, "cadenza 0.2.0")
	for _, c := range []struct {
		name, from   string
		args         []string
		reason, next string
	}{
		{"an older one by name", "v0.2.1", []string{"upgrade", "--version", "v0.2.0"}, "0.2.0 is older than this cadenza (0.2.1)", "CADENZA_VERSION=v0.2.0"},
		{"only looking", "0.2.1", []string{"upgrade", "--check", "--version", "0.2.0"}, "0.2.0 is older than this cadenza (0.2.1)", "CADENZA_VERSION=v0.2.0"},
		{"newer than the latest", "0.2.1", []string{"upgrade"}, "0.2.0 is older than this cadenza (0.2.1)", ""},
		{"the same", "0.2.0", []string{"upgrade"}, "this cadenza is already 0.2.0", ""},
		{"a build from a commit", "v0.2.1-3-g05ab2949", []string{"upgrade"}, "0.2.0 is older than this cadenza (0.2.1-3-g05ab2949)", ""},
		{"no release", "dev", []string{"upgrade"}, "this cadenza (dev) is not a release", ""},
		{"an update to install", "0.1.8", []string{"upgrade", "--check"}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out, text, errs bytes.Buffer
			a := upgradeApp(rel, fakeInstall(t), &out, &errs)
			a.Version = c.from
			code := a.Run(c.args)
			var got map[string]any
			if code != 0 || json.Unmarshal(out.Bytes(), &got) != nil || got["upgraded"] != false {
				t.Fatalf("%d %s %s", code, &out, &errs)
			}
			reason, _ := got["reason"].(string)
			next, _ := got["next"].(string)
			if !strings.HasPrefix(reason, c.reason) || (reason == "") != (c.reason == "") {
				t.Errorf("reason %q, want %q", reason, c.reason)
			}
			if !strings.Contains(next, c.next) || (next == "") != (c.next == "") {
				t.Errorf("next %q, want %q", next, c.next)
			}
			a = upgradeApp(rel, fakeInstall(t), &text, &errs)
			a.JSON, a.Version = false, c.from
			if code := a.Run(c.args); code != 0 || !strings.Contains(text.String(), c.reason) {
				t.Errorf("a person reads: %d %s", code, &text)
			}
		})
	}
}

// 0.2.01 compares like 0.2.1, but no release has that name.
func TestUpgradeRefusesAVersionNoReleaseHas(t *testing.T) {
	var out, errs bytes.Buffer
	a := upgradeApp(newRelease(t, "cadenza 0.2.1"), fakeInstall(t), &out, &errs)
	a.Version = "0.2.1"
	if code := a.Run([]string{"upgrade", "--version", "0.2.01"}); code != 1 || !strings.Contains(errs.String(), "is not a release version") {
		t.Fatalf("%d %s %s", code, &out, &errs)
	}
}

// The command for an older release replaces the cadenza that names it, not
// another one on PATH. The test's own copy of it runs here with a stand-in for
// the installer, which says what it was given; PowerShell also keeps the
// settings it had before.
func TestTheOlderReleaseReplacesThisCadenza(t *testing.T) {
	folder := t.TempDir()
	dir := filepath.Join(folder, "it's Mai\u2019s tools")
	const repo = "https://raw.githubusercontent.com/mutex-solutions/cadenza/main/"
	for _, c := range []struct{ goos, shell, program, command, given, want string }{
		{"linux", "sh", "cadenza", "curl -fsSL " + repo + "install.sh | CADENZA_VERSION=v0.2.0 CADENZA_INSTALL_DIR='" + filepath.Join(folder, `it'\''s Mai`+"\u2019s tools") + "' sh",
			`curl() { echo 'echo "$CADENZA_VERSION|$CADENZA_INSTALL_DIR"'; }; CADENZA_INSTALL_DIR=/elsewhere; `, "v0.2.0|" + dir + "\n"},
		{"windows", "pwsh", "cadenza.exe", `& { $v, $d = $env:CADENZA_VERSION, $env:CADENZA_INSTALL_DIR; try { $env:CADENZA_VERSION = 'v0.2.0'; $env:CADENZA_INSTALL_DIR = '` +
			filepath.Join(folder, "it''s Mai\u2019\u2019s tools") + "'; irm " + repo + "install.ps1 | iex } finally { $env:CADENZA_VERSION, $env:CADENZA_INSTALL_DIR = $v, $d } }",
			// Without the first word Windows gives the output in the console's old letters.
			`[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); function Invoke-RestMethod { '"$env:CADENZA_VERSION|$env:CADENZA_INSTALL_DIR"' }; $env:CADENZA_VERSION = 'v9'; $env:CADENZA_INSTALL_DIR = $null; `,
			"v0.2.0|" + dir + "\nv9|\n"},
	} {
		t.Run(c.shell, func(t *testing.T) {
			var out, errs bytes.Buffer
			a := upgradeApp(newRelease(t, "cadenza 0.2.0"), filepath.Join(dir, "cadenza"), &out, &errs)
			a.Version, a.Self.GOOS = "0.2.1", c.goos
			var got struct{ Next string }
			if code := a.Run([]string{"upgrade", "--version", "0.2.0"}); code != 0 || json.Unmarshal(out.Bytes(), &got) != nil {
				t.Fatalf("%d %s %s", code, &out, &errs)
			}
			givesOnly(t, got.Next, c.command, func(said string) string {
				rest, start := strings.CutPrefix(said, "run `")
				command, end := strings.CutSuffix(rest, "` to install 0.2.0 anyway, as "+filepath.Join(dir, c.program))
				if !start || !end {
					return ""
				}
				return command
			})
			if _, err := exec.LookPath(c.shell); err != nil {
				t.Skip("no " + c.shell + " here")
			}
			args := []string{"-c", c.given + c.command}
			if c.shell == "pwsh" {
				args = []string{"-NoProfile", "-Command", c.given + c.command + `; "$env:CADENZA_VERSION|$env:CADENZA_INSTALL_DIR"`}
			}
			said, err := exec.CommandContext(t.Context(), c.shell, args...).CombinedOutput() //nolint:gosec // the test's own command, on a stand-in installer
			if err != nil || strings.ReplaceAll(string(said), "\r\n", "\n") != c.want {
				t.Fatalf("%s\ngives %v %q, want %q", c.command, err, said, c.want)
			}
		})
	}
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
	if command("run `"+want) == want {
		t.Fatal("the test takes a hint without the name of the program it replaces")
	}
	for _, wrong := range []string{strings.Replace(want, "/", "/elsewhere/", 1), want + " more", want + "; more", want + "\nmore"} {
		if command(strings.ReplaceAll(said, want, wrong)) == want {
			t.Errorf("the test does not notice %s", wrong)
		}
	}
}

// A pre-release upgrades to the next one of the same version, and to the
// release itself, never back.
func TestUpgradeBetweenPreReleases(t *testing.T) {
	rel := newRelease(t, "cadenza new")
	for _, c := range []struct {
		from, to string
		newer    bool
	}{{"0.4.0-rc.1", "0.4.0-rc.2", true}, {"0.4.0-rc.9", "0.4.0-rc.10", true}, {"0.4.0-rc.2", "0.4.0", true},
		{"0.4.0-rc.2", "0.4.0-rc.1", false}, {"0.4.0", "0.4.0-rc.2", false}} {
		var out, errs bytes.Buffer
		a := upgradeApp(rel, fakeInstall(t), &out, &errs)
		a.Version = c.from
		code := a.Run([]string{"upgrade", "--check", "--version", c.to})
		var result map[string]any
		if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result["update_available"] != c.newer {
			t.Errorf("%s to %s: %d %s %s", c.from, c.to, code, out.String(), errs.String())
		}
	}
}

func TestUpgradeRefusals(t *testing.T) {
	rel := newRelease(t, "cadenza 0.2.0")
	t.Run("bad checksum", func(t *testing.T) {
		exe := fakeInstall(t)
		good := rel.checksum
		rel.checksum = strings.Repeat("0", 64)
		defer func() { rel.checksum = good }()
		_, e, code := runUpgrade(t, rel, exe)
		if code != spec.ExitError || !strings.Contains(e["error"], "checksums.txt") {
			t.Fatalf("%d %v", code, e)
		}
		if b, _ := os.ReadFile(exe); string(b) != "cadenza 0.1.8" {
			t.Fatal("a bad download must change nothing")
		}
	})
	t.Run("homebrew", func(t *testing.T) {
		exe := filepath.Join(t.TempDir(), "Cellar", "cadenza", "0.1.8", "bin", "cadenza")
		_, e, code := runUpgrade(t, rel, exe)
		if code != spec.ExitError || e["fix"] != "brew upgrade cadenza" {
			t.Fatalf("%d %v", code, e)
		}
	})
	t.Run("no such release", func(t *testing.T) {
		_, e, code := runUpgrade(t, rel, fakeInstall(t), "--version", "9.9.9")
		if code != spec.ExitNotFound || e["kind"] != string(kernel.KindNotFound) {
			t.Fatalf("%d %v", code, e)
		}
	})
	t.Run("version with a path", func(t *testing.T) {
		exe := fakeInstall(t)
		_, e, code := runUpgrade(t, rel, exe, "--version", "0/../../../../../evil/repo/releases/download/v1")
		if code != spec.ExitError || e["kind"] != string(kernel.KindInvalid) {
			t.Fatalf("%d %v", code, e)
		}
	})
	t.Run("already the latest", func(t *testing.T) {
		exe := fakeInstall(t)
		o, _, code := runUpgrade(t, rel, exe, "--version", "0.1.8")
		if code != 0 || o["upgraded"] != false {
			t.Fatalf("%d %v", code, o)
		}
	})
}

func TestUpgradeRefusesAFolderItCannotWrite(t *testing.T) {
	rel := newRelease(t, "cadenza 0.2.0")
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder this user cannot write to")
	}
	exe := fakeInstall(t)
	if err := os.Chmod(filepath.Dir(exe), 0o500); err != nil { //nolint:gosec // a read-only folder is the point
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(filepath.Dir(exe), 0o700); err != nil { //nolint:gosec // writable again, for cleanup
			t.Error(err)
		}
	})
	_, e, code := runUpgrade(t, rel, exe)
	if code != spec.ExitError || !strings.Contains(e["fix"], "sudo cadenza upgrade") {
		t.Fatalf("%d %v", code, e)
	}
}

// versionServer is the API at version server, refusing CLIs before minimum.
func versionServer(t *testing.T, server, minimum string) *httptest.Server {
	e := testkit.New(t)
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Legal: e.Legal, Files: e.Files, Catalog: e.Catalog,
		Notify: e.Notify, FileShare: e.FileShare, Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: server, MinCLIVersion: minimum}))
	t.Cleanup(srv.Close)
	return srv
}

// An old CLI gets one line: what is wrong and the command that fixes it.
func TestOutdatedCLIGetsTheUpdateCommand(t *testing.T) {
	srv := versionServer(t, "0.3.0", "0.2.0")
	for cli, fix := range map[string]string{"0.1.7": "install.sh", "0.1.9": "run: cadenza upgrade"} {
		w := newWorld(t)
		var out bytes.Buffer
		a := w.app(&out)
		a.Version = cli
		code := a.Run([]string{"login", srv.URL, "--no-browser"})
		line := strings.TrimSpace(w.stderr.String())
		var e map[string]string
		if err := json.Unmarshal([]byte(line), &e); err != nil || strings.Count(line, "\n") != 0 {
			t.Fatalf("%s: want one JSON line, got %q", cli, line)
		}
		want := "this cadenza is " + cli + "; the server (0.3.0) needs 0.2.0 or newer"
		if code != spec.ExitError || e["kind"] != "outdated" || e["error"] != want || !strings.Contains(e["fix"], fix) {
			t.Fatalf("%s: exit %d %v", cli, code, e)
		}
	}
}

func TestNewerCLIIsTold(t *testing.T) {
	srv := versionServer(t, "0.2.4", "0.1.0")
	w := newWorld(t)
	var out bytes.Buffer
	a := w.app(&out)
	a.Version = "0.3.0"
	err := a.do(context.Background(), srv.URL, "me", nil, nil, "", nil, nil)
	var ke *kernel.Error
	if !errors.As(err, &ke) || !strings.Contains(ke.Msg, "this cadenza (0.3.0) is newer than the server (0.2.4)") {
		t.Fatalf("error: %v", err)
	}
	if ke.Fix == "" {
		t.Fatal("the server's own fix must stay")
	}
	if note := versionNote("0.3.0", spec.Version{Server: "0.2.4"}); !strings.Contains(note, "ask whoever runs the server to upgrade it") {
		t.Fatalf("status note: %q", note)
	}
	if note := versionNote("0.2.1", spec.Version{Server: "0.2.4", MinCLIVersion: "0.1.0"}); note != "" {
		t.Fatalf("a patch apart is no news: %q", note)
	}
}

// The probe reads the new binary's version in either format a release
// prints: JSON, or plain text from an older release or a terminal.
func TestRunVersionReadsJSONAndPlainText(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as the fake binary")
	}
	for out, want := range map[string]string{`{"cadenza":"0.3.0"}`: "0.3.0", "cadenza 0.2.11": "0.2.11"} {
		exe := filepath.Join(t.TempDir(), "cadenza")
		script := "#!/bin/sh\n[ \"$1\" = version ] && [ \"$" + noGuideRefreshEnv + "\" = 1 ] && echo '" + out + "'\n"
		if err := os.WriteFile(exe, []byte(script), 0o700); err != nil { //nolint:gosec // a fake program
			t.Fatal(err)
		}
		if got, err := runVersion(context.Background(), exe); err != nil || got != want {
			t.Errorf("%s: %q %v", out, got, err)
		}
	}
}

// Releases 0.2.8 to 0.2.11 check the new binary by running `version` with
// only the no-refresh variable set and reading JSON; a person still gets text.
func TestVersionAnswersTheOldUpgradeProbeInJSON(t *testing.T) {
	for env, want := range map[string]string{noGuideRefreshEnv: `{"cadenza":"0.3.0"}` + "\n", "": "cadenza 0.3.0\n"} {
		var out bytes.Buffer
		a := &App{Stdout: &out, Stderr: io.Discard, Version: "0.3.0", ConfigDir: t.TempDir(),
			Getenv: func(k string) string {
				if k == env {
					return "1"
				}
				return ""
			}}
		if code := a.Run([]string{"version"}); code != 0 || out.String() != want {
			t.Errorf("env %q: exit %d, printed %q, want %q", env, code, out.String(), want)
		}
	}
}
