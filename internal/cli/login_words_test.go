package cli

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestWithSchemeGuessesHTTPOnlyForLocalAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"cadenza.mutex.solutions":          "https://cadenza.mutex.solutions",
		"cadenza.example.com:8443/x":       "https://cadenza.example.com:8443/x",
		"localhost:24817":                  "http://localhost:24817",
		"127.0.0.1:24817":                  "http://127.0.0.1:24817",
		"192.168.1.20:24817":               "http://192.168.1.20:24817",
		"100.101.1.2:24817":                "http://100.101.1.2:24817",
		"studio.tail.ts.net:24817":         "http://studio.tail.ts.net:24817",
		"STUDIO.TS.NET:24817/x":            "http://STUDIO.TS.NET:24817/x",
		"studio.tail.ts.net":               "https://studio.tail.ts.net",
		"studio.tail.ts.net:443":           "https://studio.tail.ts.net:443",
		"https://studio.tail.ts.net:24817": "https://studio.tail.ts.net:24817",
		"studio.ts.net.example:24817":      "https://studio.ts.net.example:24817",
		"studio.local:24817":               "http://studio.local:24817",
		"nas:24817":                        "http://nas:24817",
		"[::1]:24817":                      "http://[::1]:24817",
		"8.8.8.8":                          "https://8.8.8.8",
		"https://cadenza.mutex.solutions":  "https://cadenza.mutex.solutions",
		"http://192.168.1.20:24817":        "http://192.168.1.20:24817",
	} {
		if got := withScheme(in); got != want {
			t.Errorf("withScheme(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoginRefusesHTTPSDowngrade(t *testing.T) {
	check := newHTTPClient().CheckRedirect
	start, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://studio.tail.ts.net:24817", nil)
	next, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://studio.tail.ts.net:24817", nil)
	if check == nil || check(next, []*http.Request{start}) == nil {
		t.Fatal("followed a redirect from https to http")
	}
	if err := check(start, []*http.Request{start}); err != nil {
		t.Errorf("refused a secure redirect: %v", err)
	}
}

// An address typed without http:// pairs as well as the full one.
func TestLoginWithoutTheScheme(t *testing.T) {
	w := newWorld(t)
	addr := strings.TrimPrefix(w.srv.URL, "http://")
	out := w.mustRun("login", addr, "--no-browser")
	if out["server"] != w.srv.URL {
		t.Fatalf("paired with %v, want %s", out["server"], w.srv.URL)
	}
}

func TestLoginErrorsNameCadenzaHosted(t *testing.T) {
	w := newWorld(t)
	if _, code := w.run("login"); code != spec.ExitError || !strings.Contains(w.stderr.String(), "cadenza login cadenza.mutex.solutions") {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	w.stderr.Reset()
	if _, code := w.run("login", "127.0.0.1:1"); code != spec.ExitUnreachable || !strings.Contains(w.stderr.String(), "cadenza-server address") {
		t.Fatalf("unreachable: exit %d: %s", code, w.stderr.String())
	}
}

// Away from the server's computer the CLI leads with the code; on it, with
// the link the setup browser is signed in at.
func TestApproveStepsDependOnTheAddress(t *testing.T) {
	lan := approveSteps("http://192.168.1.20:24817", "vm-03", "http://192.168.1.20:24817/machines?pair=X")
	if !strings.HasPrefix(lan, "  Approve this computer in a browser already signed in") || !strings.Contains(lan, "vm-03") {
		t.Fatalf("LAN steps:\n%s", lan)
	}
	local := approveSteps("http://localhost:24817", "vm-03", "http://localhost:24817/machines?pair=X")
	if !strings.HasPrefix(local, "  Approve this computer: open http://localhost:24817/machines") {
		t.Fatalf("local steps:\n%s", local)
	}
}

// What a person reads after pairing: labels in words, no error-like lines,
// and setup ends with what to do next.
func TestOutputAfterPairingReadsAsSuccess(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.env = map[string]string{}
	var out bytes.Buffer
	app := w.app(&out)
	app.JSON = false
	if code := app.Run([]string{"status"}); code != 0 {
		t.Fatalf("status exit %d: %s", code, w.stderr.String())
	}
	for _, bad := range []string{"Machine:", "Cli:", "none found", "pass --session"} {
		if strings.Contains(out.String(), bad) {
			t.Errorf("status shows %q:\n%s", bad, out.String())
		}
	}
	if !strings.Contains(out.String(), "This computer:") {
		t.Errorf("status:\n%s", out.String())
	}

	out.Reset()
	if code := app.Run([]string{"--version"}); code != 0 || !strings.Contains(out.String(), "cadenza 0.1.0") {
		t.Fatalf("--version: exit %d %q", code, out.String())
	}

	out.Reset()
	if code := app.Run([]string{"help", "login"}); code != 0 || !strings.Contains(out.String(), "--no-browser") ||
		!strings.Contains(out.String(), "print the approval link instead of opening it") || !strings.Contains(out.String(), "Cadenza Hosted") {
		t.Fatalf("help login:\n%s", out.String())
	}
}

func TestSetupCheckForAPerson(t *testing.T) {
	m := newMachine(t)
	if _, errOut, code := m.run("1.2.3", "setup"); code != 0 {
		t.Fatalf("setup: %d %s", code, errOut)
	}
	out, _, code := m.runHuman("1.2.3", "setup", "--check")
	if code != 0 || !strings.HasPrefix(out, "✓ The Cadenza guide is up to date (1.2.3).") {
		t.Fatalf("check: %d\n%s", code, out)
	}
	if strings.Contains(out, "old block") || strings.Contains(out, "form=") || strings.Contains(out, "status=") {
		t.Fatalf("check shows internals:\n%s", out)
	}
	out, _, _ = m.runHuman("1.2.3", "setup")
	if !strings.Contains(out, "\nNext: Start a new agent session") {
		t.Fatalf("setup:\n%s", out)
	}
}

// runHuman is run with the output a person sees.
func (m *machine) runHuman(version string, args ...string) (string, string, int) {
	m.t.Helper()
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }, ConfigDir: m.path("config"),
		Cwd: m.path(m.cwd), Home: m.path("home"), Version: version}
	code := a.Run(args)
	return out.String(), errOut.String(), code
}
