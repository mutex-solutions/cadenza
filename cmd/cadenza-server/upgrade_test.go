package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/testkit/sigtest"
)

// fakeRelease is a releases page whose latest release is latest, with a
// cadenza-server for linux/amd64 in every release it has.
type fakeRelease struct {
	srv      *httptest.Server
	latest   string
	checksum string // overrides the archive's real checksum when set
	// sign, when set, makes the signature file each release has.
	sign   func(sums []byte, version string) []byte
	signer selfupdate.Signer
}

func serverArchive(t *testing.T, program string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "cadenza-server", Mode: 0o755, Size: int64(len(program)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, werr := tw.Write([]byte(program))
	if err := errors.Join(werr, tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newFakeRelease(t *testing.T, latest string, versions ...string) *fakeRelease {
	t.Helper()
	r := &fakeRelease{latest: latest}
	archives := map[string][]byte{}
	for _, v := range append(versions, latest) {
		archives[v] = serverArchive(t, "cadenza-server "+v)
	}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/latest" {
			http.Redirect(w, req, "/tag/v"+r.latest, http.StatusFound)
			return
		}
		for v, a := range archives {
			sum := sha256.Sum256(a)
			check := hex.EncodeToString(sum[:])
			if r.checksum != "" {
				check = r.checksum
			}
			sums := check + "  cadenza-server_linux_amd64.tar.gz\n"
			switch req.URL.Path {
			case "/download/v" + v + "/checksums.txt":
				io.WriteString(w, sums)
				return
			case "/download/v" + v + "/" + selfupdate.SignatureName:
				if r.sign == nil {
					break
				}
				w.Write(r.sign([]byte(sums), v))
				return
			case "/download/v" + v + "/cadenza-server_linux_amd64.tar.gz":
				w.Write(a)
				return
			}
		}
		http.NotFound(w, req)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// fakeServerProbe reports the version written in a fake binary.
func fakeServerProbe(_ context.Context, path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return selfupdate.ParseVersion(b)
}

type upgradeRun struct {
	u   upgrader
	out *bytes.Buffer
	ran *[]string
}

// installedServer is cadenza-server version installed by install-server.sh
// in a temporary home, upgrading from rel.
func installedServer(t *testing.T, rel *fakeRelease, version string) upgradeRun {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", "")
	// Without links, as upgrade has its own path: the folder of macOS is behind one.
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("CADENZA_CONFIG_DIR", "")
	exe := filepath.Join(home, ".local", "bin", "cadenza-server")
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("cadenza-server "+version), 0o700); err != nil { //nolint:gosec // a fake program
		t.Fatal(err)
	}
	var out bytes.Buffer
	var ran []string
	u := upgrader{version: version, releases: selfupdate.Source{HTTP: rel.srv.Client(), BaseURL: rel.srv.URL, Signer: rel.signer},
		exe: exe, goos: "linux", goarch: "amd64", probe: fakeServerProbe, schemas: func(context.Context, string) string { return "" }, home: home, out: &out,
		run: func(_ context.Context, name string, args ...string) error {
			ran = append(ran, name+" "+strings.Join(args, " "))
			return nil
		},
		// The service starts whatever program is installed.
		answering: func(ctx context.Context) (string, error) { return fakeServerProbe(ctx, exe) }}
	return upgradeRun{u: u, out: &out, ran: &ran}
}

func (r upgradeRun) binary(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(r.u.exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeUnit(t *testing.T, home, exe string) {
	t.Helper()
	unit := filepath.Join(home, ".config", "systemd", "user", "cadenza-server.service")
	if err := os.MkdirAll(filepath.Dir(unit), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("[Service]\nExecStart=\""+exe+"\" serve\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestServerUpgradeReplacesTheBinaryAndRestartsTheService(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0")
	r := installedServer(t, rel, "0.2.11")
	writeUnit(t, r.u.home, r.u.exe)

	if err := runUpgrade(context.Background(), r.u, []string{"--check"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.out.String(), "v0.2.11 can be updated to v0.3.0") || r.binary(t) != "cadenza-server 0.2.11" {
		t.Fatalf("--check: %q, binary %q", r.out, r.binary(t))
	}
	r.out.Reset()
	if err := runUpgrade(context.Background(), r.u, nil); err != nil {
		t.Fatal(err)
	}
	if r.binary(t) != "cadenza-server 0.3.0" {
		t.Fatalf("binary: %q", r.binary(t))
	}
	for _, want := range []string{"Updated cadenza-server v0.2.11 → v0.3.0", "cadenza-server backup <file>", backupsDoc, "v0.3.0 is running"} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, r.out)
		}
	}
	if len(*r.ran) != 1 || (*r.ran)[0] != "systemctl --user restart cadenza-server.service" {
		t.Fatalf("restart: %v", *r.ran)
	}
}

// What an upgrade that was killed left beside the program goes with the next
// one, also when there is nothing newer to install; --check changes nothing.
func TestServerUpgradeRemovesWhatAKilledOneLeft(t *testing.T) {
	for _, version := range []string{"0.2.0", "0.3.0"} {
		r := installedServer(t, newFakeRelease(t, "0.3.0"), version)
		left := filepath.Join(filepath.Dir(r.u.exe), ".cadenza-server-new-123456")
		if err := os.WriteFile(left, []byte("half a server"), 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(left, old, old); err != nil {
			t.Fatal(err)
		}
		if err := runUpgrade(t.Context(), r.u, []string{"--check"}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(left); err != nil {
			t.Errorf("--check from %s: %v", version, err)
		}
		if err := runUpgrade(t.Context(), r.u, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the upgrade from %s kept %s: %v", version, left, err)
		}
	}
}

// Following --check line by line backs up before it updates, and gets the
// version that was asked for.
func TestServerUpgradeCheckNamesTheBackupFirst(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0", "0.2.5", "0.2.12")
	for _, c := range []struct {
		args   []string
		update string
		older  bool
	}{
		{[]string{"--check"}, "cadenza-server upgrade\n", false},
		{[]string{"--check", "--version", "v0.2.12"}, "cadenza-server upgrade --version 0.2.12\n", false},
		{[]string{"--check", "--version", "0.2.5"}, "cadenza-server upgrade --version 0.2.5\n", true},
	} {
		r := installedServer(t, rel, "0.2.11")
		if err := runUpgrade(t.Context(), r.u, c.args); err != nil {
			t.Fatal(err)
		}
		out := r.out.String()
		backup, update := strings.Index(out, r.u.backupCommand()), strings.Index(out, c.update)
		if backup < 0 || update < backup || !strings.Contains(out, backupsDoc) {
			t.Errorf("%v must name the backup, then %q:\n%s", c.args, c.update, out)
		}
		if strings.Contains(out, "it will not start on a database") != c.older {
			t.Errorf("%v: a warning about going back is wanted: %v\n%s", c.args, c.older, out)
		}
		if len(*r.ran) != 0 || r.binary(t) != "cadenza-server 0.2.11" {
			t.Errorf("%v changed something: ran %v, binary %q", c.args, *r.ran, r.binary(t))
		}
	}
}

// Without a service for this binary, it says to restart; nothing is run.
func TestServerUpgradeWithoutAServiceSaysToRestart(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0")
	r := installedServer(t, rel, "0.2.11")
	writeUnit(t, r.u.home, "/somewhere/else/cadenza-server")
	if err := runUpgrade(context.Background(), r.u, nil); err != nil {
		t.Fatal(err)
	}
	if len(*r.ran) != 0 || !strings.Contains(r.out.String(), "Restart cadenza-server to run v0.3.0.") {
		t.Fatalf("ran %v, output %q", *r.ran, r.out)
	}
}

// launchd forgets an agent stopped with "launchctl bootout", and a restart
// fails: then it is started from its file. One that launchd still knows isn't.
func TestServerUpgradeLaunchdRestart(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0")
	unknown := errors.New("exit status 113")
	for name, c := range map[string]struct {
		fails map[string]error
		ran   []string
		says  string
	}{
		"running":                {nil, []string{"kickstart"}, ""},
		"stopped before":         {map[string]error{"kickstart": unknown, "print": unknown}, []string{"kickstart", "print", "bootstrap"}, ""},
		"known, but won't start": {map[string]error{"kickstart": unknown}, []string{"kickstart", "print"}, "run: launchctl kickstart -k gui/"},
		"no way to start it": {map[string]error{"kickstart": unknown, "print": unknown, "bootstrap": unknown},
			[]string{"kickstart", "print", "bootstrap"}, "run: launchctl bootstrap gui/"},
	} {
		t.Run(name, func(t *testing.T) {
			r := installedServer(t, rel, "0.2.11")
			r.u.goos = "darwin"
			plist := filepath.Join(r.u.home, "Library", "LaunchAgents", launchdLabel+".plist")
			if err := os.MkdirAll(filepath.Dir(plist), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(plist, []byte("<string>"+r.u.exe+"</string>"), 0o600); err != nil {
				t.Fatal(err)
			}
			domain := launchdDomain()
			full := map[string]string{
				"kickstart": "launchctl kickstart -k " + domain + "/" + launchdLabel,
				"print":     "launchctl print " + domain + "/" + launchdLabel,
				"bootstrap": "launchctl bootstrap " + domain + " " + plist,
			}
			var ran, want []string
			r.u.run = func(_ context.Context, name string, args ...string) error {
				ran = append(ran, name+" "+strings.Join(args, " "))
				return c.fails[args[0]]
			}
			for _, verb := range c.ran {
				want = append(want, full[verb])
			}
			r.u.answering = func(context.Context) (string, error) { return "0.3.0", nil }
			err := r.u.restart(t.Context(), "0.2.11", "0.3.0", false)
			if !slices.Equal(ran, want) {
				t.Errorf("ran %q, want %q", ran, want)
			}
			if c.says == "" && err != nil || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
				t.Errorf("says %v, want %q", err, c.says)
			}
		})
	}
}

func TestServerUpgradeVersions(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0", "0.2.9")
	t.Run("already the latest", func(t *testing.T) {
		r := installedServer(t, rel, "0.3.0")
		if err := runUpgrade(context.Background(), r.u, nil); err != nil || !strings.Contains(r.out.String(), "v0.3.0 is the latest release") {
			t.Fatalf("%v %q", err, r.out)
		}
	})
	t.Run("no downgrade to the latest", func(t *testing.T) {
		r := installedServer(t, rel, "0.4.0")
		if err := runUpgrade(context.Background(), r.u, nil); err != nil || r.binary(t) != "cadenza-server 0.4.0" {
			t.Fatalf("%v %q", err, r.binary(t))
		}
		if !strings.Contains(r.out.String(), "pass --version") {
			t.Fatalf("%q", r.out)
		}
	})
	t.Run("downgrade with --version", func(t *testing.T) {
		r := installedServer(t, rel, "0.3.0")
		if err := runUpgrade(context.Background(), r.u, []string{"--version", "v0.2.9"}); err != nil {
			t.Fatal(err)
		}
		if r.binary(t) != "cadenza-server 0.2.9" || !strings.Contains(r.out.String(), "restore a backup v0.2.9 made") {
			t.Fatalf("%q %q", r.binary(t), r.out)
		}
	})
	t.Run("no such release", func(t *testing.T) {
		r := installedServer(t, rel, "0.3.0")
		if err := runUpgrade(context.Background(), r.u, []string{"--version=9.9.9"}); err == nil || !strings.Contains(err.Error(), "no release v9.9.9") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("bad flags", func(t *testing.T) {
		r := installedServer(t, rel, "0.3.0")
		for _, args := range [][]string{{"--version", "0/../../evil"}, {"--nope"}, {"--version"}} {
			if err := runUpgrade(context.Background(), r.u, args); err == nil {
				t.Errorf("%v must fail", args)
			}
		}
	})
}

func TestServerUpgradeBadChecksumChangesNothing(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0")
	rel.checksum = strings.Repeat("0", 64)
	r := installedServer(t, rel, "0.2.11")
	writeUnit(t, r.u.home, r.u.exe)
	err := runUpgrade(context.Background(), r.u, nil)
	if err == nil || !strings.Contains(err.Error(), "checksums.txt") {
		t.Fatalf("%v", err)
	}
	if r.binary(t) != "cadenza-server 0.2.11" || len(*r.ran) != 0 {
		t.Fatalf("a bad download must change nothing: %q %v", r.binary(t), *r.ran)
	}
}

// signedRelease is a releases page whose releases the release workflow signed.
func signedRelease(t *testing.T, latest string) (*fakeRelease, *sigtest.CA) {
	t.Helper()
	ca := sigtest.NewCA(t)
	rel := newFakeRelease(t, latest)
	rel.signer = ca.Signer()
	rel.sign = func(sums []byte, version string) []byte { return ca.Sign(t, sums, version) }
	return rel, ca
}

func TestServerUpgradeInstallsASignedRelease(t *testing.T) {
	rel, _ := signedRelease(t, "0.3.6")
	r := installedServer(t, rel, "0.3.5")
	if err := runUpgrade(context.Background(), r.u, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.binary(t); got != "cadenza-server 0.3.6" {
		t.Fatalf("binary: %q", got)
	}
}

func TestServerUpgradeRefusesAReleaseItCannotProve(t *testing.T) {
	cases := []struct {
		name string
		sign func(ca *sigtest.CA) func([]byte, string) []byte
		says []string
	}{
		{"no signature", func(*sigtest.CA) func([]byte, string) []byte { return nil },
			[]string{"release v0.3.6 has no signature (checksums.txt.sigstore.json)", "nothing was changed"}},
		{"the signature of other checksums", func(ca *sigtest.CA) func([]byte, string) []byte {
			return func(_ []byte, v string) []byte { return ca.Sign(t, []byte("other"), v) }
		}, []string{"the signature of release v0.3.6 is wrong", "nothing was changed"}},
		{"the signature of another release", func(ca *sigtest.CA) func([]byte, string) []byte {
			return func(sums []byte, _ string) []byte { return ca.Sign(t, sums, "0.3.5") }
		}, []string{"the signature of release v0.3.6 is wrong", "refs/tags/v0.3.5"}},
		{"signed under an authority this server does not know", func(*sigtest.CA) func([]byte, string) []byte {
			other := sigtest.NewCA(t)
			return func(sums []byte, v string) []byte { return other.Sign(t, sums, v) }
		}, []string{"this cadenza-server is too old to check the signature of release v0.3.6", "install-server.sh"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rel, ca := signedRelease(t, "0.3.6")
			rel.sign = c.sign(ca)
			r := installedServer(t, rel, "0.3.5")
			err := runUpgrade(context.Background(), r.u, nil)
			if err == nil {
				t.Fatal("the upgrade went through")
			}
			for _, want := range c.says {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
			if got := r.binary(t); got != "cadenza-server 0.3.5" {
				t.Fatalf("binary changed: %q", got)
			}
			if len(*r.ran) != 0 {
				t.Fatalf("ran %v", *r.ran)
			}
		})
	}
}

// A release from before signing has no signature file; naming it installs it
// on its checksum.
func TestServerUpgradeInstallsANamedReleaseFromBeforeSigning(t *testing.T) {
	rel := newFakeRelease(t, "0.3.6", "0.3.3")
	r := installedServer(t, rel, "0.3.6")
	if err := runUpgrade(context.Background(), r.u, []string{"--version", "0.3.3"}); err != nil {
		t.Fatal(err)
	}
	if got := r.binary(t); got != "cadenza-server 0.3.3" {
		t.Fatalf("binary: %q", got)
	}
}

func TestServerUpgradeHomebrew(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0")
	r := installedServer(t, rel, "0.2.11")
	r.u.exe = "/opt/homebrew/Cellar/cadenza-server/0.2.11/bin/cadenza-server"
	err := runUpgrade(context.Background(), r.u, nil)
	if err == nil || !strings.Contains(err.Error(), "brew upgrade cadenza-server && brew services restart cadenza-server") {
		t.Fatalf("homebrew: %v", err)
	}
	if doc := strings.Index(err.Error(), backupsDoc); doc < 0 || doc > strings.Index(err.Error(), "brew upgrade cadenza-server") {
		t.Errorf("homebrew: the backup must come before the upgrade: %v", err)
	}
}

func TestServerUpgradeInAContainer(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0")
	r := installedServer(t, rel, "0.2.11")
	r.u.inDocker = true
	if err := runUpgrade(context.Background(), r.u, nil); err == nil {
		t.Fatal("in a container nothing is replaced, so the upgrade fails")
	}
	for _, want := range []string{"docker compose pull && docker compose up -d", "CADENZA_VERSION=v0.3.0", "docker pull " + image + ":v0.3.0", backupsDoc} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("docker output lacks %q:\n%s", want, r.out)
		}
	}
	if r.binary(t) != "cadenza-server 0.2.11" || len(*r.ran) != 0 {
		t.Fatal("in a container the binary stays")
	}
	r.out.Reset()
	if err := runUpgrade(context.Background(), r.u, []string{"--check"}); err != nil || !strings.Contains(r.out.String(), "docker compose pull") {
		t.Fatalf("--check in a container: %v %q", err, r.out)
	}
	r.out.Reset()
	r.u.version = "0.4.0"
	if err := runUpgrade(context.Background(), r.u, nil); err != nil || !strings.Contains(r.out.String(), "v0.4.0 is newer than the latest release (v0.3.0)") ||
		strings.Contains(r.out.String(), "docker compose pull") {
		t.Fatalf("a newer server in a container: %v %q", err, r.out)
	}
	if !inContainer("/cadenza-server") {
		t.Fatal("the image's binary path means a container")
	}
}

// The probe runs the new binary and reads "cadenza-server <version>".
func TestBinaryVersionRunsTheProgram(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "cadenza-server")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n[ \"$1\" = version ] && echo 'cadenza-server 0.3.0'\n"), 0o700); err != nil { //nolint:gosec // a fake program
		t.Fatal(err)
	}
	if v, err := binaryVersion(context.Background(), exe); err != nil || v != "0.3.0" {
		t.Fatalf("%q %v", v, err)
	}
	if err := run([]string{"upgrade", "--help"}); err != nil {
		t.Fatal(err)
	}
	if u, err := defaultUpgrader(); err != nil || u.exe == "" || u.releases.BaseURL != selfupdate.DefaultReleases {
		t.Fatalf("%+v %v", u, err)
	}
}

type badCertificate struct{}

func (badCertificate) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{Cert: &x509.Certificate{}}}
}
func TestUpgradeExplainsCertificateErrors(t *testing.T) {
	u := upgrader{exe: filepath.Join(t.TempDir(), "cadenza-server"), releases: selfupdate.Source{HTTP: &http.Client{Transport: badCertificate{}}, BaseURL: "https://example.invalid"}}
	err := runUpgrade(t.Context(), u, []string{"--check"})
	if err == nil || !strings.Contains(err.Error(), "clock") {
		t.Errorf("no advice: %v", err)
	}
}
