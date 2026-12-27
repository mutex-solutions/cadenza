package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// keyRun is one run of the CLI against a server of its own.
type keyRun struct {
	out, errOut string
	code        int
	calls       []string // to the server
	reached     [][]string
	found       bool // a call about keys is known afterwards
}

// featureServer answers version with these features, or 404 with none given.
func featureServer(t *testing.T, tls bool, features []string, calls *[]string) *httptest.Server {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path)
		if features == nil || r.URL.Path != "/api/v1/version" {
			writeFakeError(w, http.StatusNotFound, "not_found", "no such API call", "")
			return
		}
		_ = json.NewEncoder(w).Encode(spec.Version{Features: features})
	})
	srv := httptest.NewUnstartedServer(h)
	if tls {
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	return srv
}

func runKey(t *testing.T, set string, tls bool, features []string, args ...string) keyRun {
	t.Helper()
	var res keyRun
	srv := featureServer(t, tls, features, &res.calls)
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	env := map[string]string{noGuideRefreshEnv: "1", "CADENZA_AGENT_KEYS": set}
	a := &App{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return env[k] },
		HTTP: srv.Client(), ConfigDir: filepath.Join(dir, "config"), Cwd: dir, Home: dir, Version: "0.1.0"}
	if err := a.saveConfig(&Config{Server: srv.URL, MachineName: "vm-03"}, "machine-key"); err != nil {
		t.Fatal(err)
	}
	a.keys.run = func(_ context.Context, args []string) error {
		res.reached = append(res.reached, args)
		return nil
	}
	res.code = a.Run(args)
	_, res.found = a.endpoint("key-ask")
	res.out, res.errOut = out.String(), errOut.String()
	return res
}

// asUnknown is what the CLI says of a word nobody ever gave a meaning.
func asUnknown(t *testing.T, args []string) keyRun {
	t.Helper()
	other := slices.Clone(args)
	for i := range other {
		if other[i] == "key" {
			other[i] = "zzz"
		}
	}
	got := runKey(t, "", true, nil, other...)
	got.errOut = strings.ReplaceAll(got.errOut, "zzz", "key")
	return got
}

// `cadenza key` is a command only when this computer and the server both have
// it on, over HTTPS. Otherwise the word is as unknown as any other, and with
// it off here the server isn't even asked.
func TestKeyIsACommandOnlyWhereBothSidesHaveItOn(t *testing.T) {
	has := append(spec.ServerFeatures(), spec.FeatureAgentKeys)
	for _, c := range []struct {
		name     string
		set      string
		tls      bool
		features []string
		on       bool
	}{
		{"both on", "on", true, has, true},
		{"on only here", "on", true, spec.ServerFeatures(), false},
		{"on only there", "", true, has, false},
		{"off here", "off", true, has, false},
		{"not the word on", "1", true, has, false},
		{"both off", "", true, spec.ServerFeatures(), false},
		{"a server without features", "on", true, []string{}, false},
		{"a server that answers 404", "on", true, nil, false},
		{"plain HTTP", "on", false, has, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, args := range [][]string{{"key"}, {"key", "--help"}, {"help", "key"}, {"key", "use", "npm", "--", "npm", "ci"},
				{"key", "--json"}, {"--json", "key"}} {
				got := runKey(t, c.set, c.tls, c.features, args...)
				if c.on {
					if got.code != 0 || len(got.reached) != 1 || !got.found {
						t.Errorf("%q: exit %d, reached %q, %s", args, got.code, got.reached, got.errOut)
					}
					continue
				}
				want := asUnknown(t, args)
				if len(got.reached) != 0 || got.found || got.code != want.code || got.code == 0 || got.out != want.out || got.errOut != want.errOut {
					t.Errorf("%q: exit %d, reached %q, said %q %q, want %q %q", args, got.code, got.reached, got.out, got.errOut, want.out, want.errOut)
				}
				if c.set != "on" && len(got.calls) != 0 {
					t.Errorf("%q asked the server: %v", args, got.calls)
				}
			}
		})
	}
}

// Help is the same whatever the switch says: it names no unfinished command.
func TestHelpDoesNotNameTheKeyCommand(t *testing.T) {
	has := append(spec.ServerFeatures(), spec.FeatureAgentKeys)
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"status", "--help"}, {"completion"}, {"__complete", "ke"}} {
		off, on := runKey(t, "", true, has, args...), runKey(t, "on", true, has, args...)
		if off.out != on.out || off.errOut != on.errOut || off.code != on.code || len(on.calls)+len(off.calls) != 0 {
			t.Errorf("%q differs: %d %q %q, %d %q %q", args, off.code, off.out, off.errOut, on.code, on.out, on.errOut)
		}
		if strings.Contains(off.out, "cadenza key") || strings.Contains(off.out, "CADENZA_AGENT_KEYS") {
			t.Errorf("%q names it: %s", args, off.out)
		}
	}
}

// Without its parts the command refuses, and says so.
func TestKeyCommandRefusesUntilItIsFinished(t *testing.T) {
	var calls []string
	srv := featureServer(t, true, []string{spec.FeatureAgentKeys}, &calls)
	a, stdout, stderr, _ := newHelpApp(t)
	a.HTTP = srv.Client()
	a.Getenv = func(k string) string { return map[string]string{"CADENZA_AGENT_KEYS": "on"}[k] }
	if err := a.saveConfig(&Config{Server: srv.URL}, "machine-key"); err != nil {
		t.Fatal(err)
	}
	if code := a.Run([]string{"key", "status"}); code != spec.ExitOf(kernel.KindUnavailable) || stdout.Len() != 0 || !strings.Contains(stderr.String(), "not finished") {
		t.Errorf("exit %d, %q, %q", code, stdout, stderr)
	}
}

// The server --server names is the one asked.
func TestServerFlagOfKey(t *testing.T) {
	for want, args := range map[string][]string{
		"https://a.example": {"use", "--server", "https://a.example", "npm"},
		"https://b.example": {"--server=https://b.example"},
		"":                  {"use", "npm", "--", "npm", "--server", "https://c.example"},
	} {
		if got := serverFlag(args); got != want {
			t.Errorf("%q: %q, want %q", args, got, want)
		}
	}
}
