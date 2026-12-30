package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// writeKey writes a console key file the way the server does and returns
// its path.
func writeKey(t *testing.T, key string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "console.key")
	if err := os.WriteFile(p, []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// On the server's own computer the console key pairs the CLI with no code
// to approve, and the pairing works like any other.
func TestLoginWithConsoleKeyPairsWithoutApproval(t *testing.T) {
	w := newWorld(t)
	key := access.NewConsoleKey()
	w.Access.EnableLocalMode(key)
	m := w.mustRun("login", w.srv.URL, "--console-key", writeKey(t, key))
	if m["paired"] != "vm-03" {
		t.Fatalf("login: %v", m)
	}
	if strings.Contains(w.stderr.String(), "Pairing code:") || !strings.Contains(w.stderr.String(), "no approval needed") {
		t.Fatalf("a local login must not ask for approval: %s", w.stderr.String())
	}
	if st := w.mustRun("status"); st["machine"] != "vm-03" {
		t.Fatalf("status %v", st)
	}
}

// A key that isn't this server's console key pairs nothing.
func TestLoginWithWrongConsoleKeyFails(t *testing.T) {
	w := newWorld(t)
	w.Access.EnableLocalMode(access.NewConsoleKey())
	if _, code := w.run("login", w.srv.URL, "--console-key", writeKey(t, access.NewConsoleKey())); code == 0 {
		t.Fatal("a wrong console key must fail")
	}
	if _, err := os.Stat(filepath.Join(w.dir, "config", "config.json")); !os.IsNotExist(err) {
		t.Fatalf("a failed login saved a pairing: %v", err)
	}
}

// The console key is never sent off this computer, and a missing file says
// whose file to read.
func TestLoginConsoleKeyStaysLocal(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{API: spec.APIVersion})
	a, _, errOut := fakeApp(t)
	if code := a.Run([]string{"login", "https://cadenza.example.com", "--console-key", writeKey(t, "cz_ck_x")}); code != spec.ExitError {
		t.Fatalf("a remote server must be refused: exit %d", code)
	}
	if !strings.Contains(errOut.String(), "on this computer") {
		t.Fatalf("the error must say why: %s", errOut.String())
	}
	errOut.Reset()
	if code := a.Run([]string{"login", f.srv.URL, "--console-key", filepath.Join(t.TempDir(), "missing")}); code != spec.ExitError {
		t.Fatalf("a missing key file must fail: exit %d", code)
	}
	if !strings.Contains(errOut.String(), "account that runs the server") {
		t.Fatalf("the error must say how to fix it: %s", errOut.String())
	}
}

// A file that can't be a console key is refused by name.
func TestLoginRefusesAFileThatIsNoConsoleKey(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{API: spec.APIVersion})
	a, _, errOut := fakeApp(t)
	if code := a.Run([]string{"login", f.srv.URL, "--console-key", writeKey(t, "one\ntwo")}); code != spec.ExitError || !strings.Contains(errOut.String(), "is not a console key") {
		t.Fatalf("exit %d %s", code, errOut.String())
	}
}

// A server that asks for its setup token is announced with where to find it.
func TestLoginNamesTheSetupToken(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{API: spec.APIVersion, SetupNeeded: true, SetupTokenNeeded: true})
	for _, wait := range []string{"--no-wait", "--no-browser"} {
		a, _, errOut := fakeApp(t)
		a.Sleep = func(context.Context, time.Duration) error { return context.Canceled }
		a.Run([]string{"login", f.srv.URL, "--console-key", writeKey(t, "cz_ck_x"), wait})
		if !strings.Contains(errOut.String(), "enter the setup token (`cadenza-server address` shows it)") {
			t.Errorf("%s: %s", wait, errOut.String())
		}
	}
}

// localPairing answers the pairing calls of a server with an owner and
// records the token pair-approve got.
func localPairing(f *fakeAPI, token *atomic.Value) {
	f.answer("POST /api/v1/pair", spec.PairStartOutput{PairID: "pr_1", Code: "KQ7-4XM", Secret: "s"})
	f.handle("POST /api/v1/pair/approve", func(w http.ResponseWriter, r *http.Request) {
		token.Store(r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"machine_id":"m_1","name":"vm-03"}`))
	})
	f.answer("POST /api/v1/pair/pr_1/poll", spec.PairPollOutput{Status: spec.PairApproved, MachineID: "m_1", MachineName: "vm-03", MachineKey: "cz_mk_x"})
}

// The command --no-wait gives runs as it is, whatever the folder of the key is
// called. In a name no Windows shell leaves alone, it gives none.
func TestLoginGivesTheConsoleKeyAsOneWord(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{API: spec.APIVersion, SetupNeeded: true})
	dir := filepath.Join(t.TempDir(), "my $(id) data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "console.key")
	if err := os.WriteFile(keyFile, []byte("cz_ck_local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for goos, want := range map[string]string{
		"linux":   "then run `cadenza login " + f.srv.URL + " --console-key '" + keyFile + "'`",
		"windows": "then run this again",
	} {
		a, _, errOut := fakeApp(t)
		a.Self.GOOS = goos
		if code := a.Run([]string{"login", f.srv.URL, "--console-key", keyFile, "--no-wait"}); code == 0 {
			t.Fatal("--no-wait must fail while setup is needed")
		}
		if !strings.Contains(errOut.String(), inJSON(want)) {
			t.Errorf("%s: got %s\nwant %s", goos, errOut.String(), want)
		}
	}
}

// A server with no owner yet: --no-wait says what to do; otherwise login
// waits for setup, opens the setup page, then pairs.
func TestLoginWithConsoleKeyWaitsForSetup(t *testing.T) {
	f := newFakeAPI(t)
	var setupDone atomic.Bool
	f.handle("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.Version{API: spec.APIVersion, SetupNeeded: !setupDone.Load()})
	})
	var token atomic.Value
	localPairing(f, &token)
	keyFile := writeKey(t, "cz_ck_local")

	a, _, errOut := fakeApp(t)
	if code := a.Run([]string{"login", f.srv.URL, "--console-key", keyFile, "--no-wait"}); code == 0 {
		t.Fatal("--no-wait must fail while setup is needed")
	}
	if !strings.Contains(errOut.String(), "choose a password") || f.called("POST /api/v1/pair") != 0 {
		t.Fatalf("--no-wait must say how to set up, and pair nothing: %s", errOut.String())
	}

	a, out, errOut := fakeApp(t)
	var opened string
	a.OpenURL = func(u string) error { opened = u; return nil }
	sleeps := 0
	a.Sleep = func(context.Context, time.Duration) error {
		sleeps++
		if sleeps == 3 {
			setupDone.Store(true)
		}
		return nil
	}
	if code := a.Run([]string{"login", f.srv.URL, "--console-key", keyFile}); code != 0 {
		t.Fatalf("login after setup: exit %d %s", code, errOut.String())
	}
	if opened != f.srv.URL || !strings.Contains(errOut.String(), "no owner yet") {
		t.Fatalf("login must open the setup page and say why it waits: opened %q, %s", opened, errOut.String())
	}
	if token.Load() != "Bearer cz_ck_local" {
		t.Fatalf("pair-approve got %v, want the console key", token.Load())
	}
	if !strings.Contains(out.String(), `"paired":"vm-03"`) {
		t.Fatalf("output %s", out.String())
	}
}

// fakeApp is a CLI with its own config dir, for fakeAPI tests.
func fakeApp(t *testing.T) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	dir := t.TempDir()
	return &App{JSON: true, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" },
		HTTP: http.DefaultClient, ConfigDir: filepath.Join(dir, "config"), Cwd: dir, Home: dir, Version: "0.1.0", Hostname: "vm-03",
		Sleep: func(context.Context, time.Duration) error { return nil }}, &out, &errOut
}
