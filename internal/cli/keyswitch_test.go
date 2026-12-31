package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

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

// `cadenza key` is a command only where the server has it on, over HTTPS, and
// this computer doesn't have it off. Otherwise the word is as unknown as any
// other, and with it off here the server isn't even asked.
func TestKeyIsACommandOnlyWhereTheServerHasItOn(t *testing.T) {
	has := append(spec.ServerFeatures(), spec.FeatureAgentKeys)
	for _, c := range []struct {
		name     string
		set      string
		tls      bool
		features []string
		on       bool
	}{
		{"both on", "on", true, has, true},
		{"another feature", "on", true, []string{"agent-keys-later"}, false},
		{"other features with a number", "on", true, []string{"agent-keys-10", "agent-keys-v-4", "agent-keys-v+4", "agent-keys-v"}, false},
		{"on only here", "on", true, spec.ServerFeatures(), false},
		{"on only there", "", true, has, true},
		{"off here", "off", true, has, false},
		{"on in other words", " Yes\n", true, has, true},
		{"a number for on", "1", true, has, true},
		{"a true here", "TRUE", true, has, true},
		{"only blanks here", " \t", true, has, true},
		{"off in large letters", "OFF", true, has, false},
		{"off with blanks", " Off\n", true, has, false},
		{"a number for off", "0", true, has, false},
		{"a false here", "False", true, has, false},
		{"a no here", "no", true, has, false},
		{"both off", "", true, spec.ServerFeatures(), false},
		{"a server without features", "on", true, []string{}, false},
		{"a server that answers 404", "on", true, nil, false},
		{"plain HTTP", "on", false, has, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, args := range [][]string{{"key"}, {"key", "--help"}, {"help", "key"}, {"key", "use", "TOKEN", "--", "tool", "test"},
				{"key", "use", "studio", "--site", "https://studio.test", "--fill", "9222", "--field", "username:name=login", "--field", "password", "--submit", "send"},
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
				if strings.HasPrefix(c.name, "off") && len(got.calls) != 0 {
					t.Errorf("%q asked the server: %v", args, got.calls)
				}
			}
		})
	}
}

// A word for the switch that nobody knows is no yes and no silent no: the command
// is refused, the server isn't asked, and the sentence names the words there are.
func TestKeyRefusesAnUnknownWordForItsSwitch(t *testing.T) {
	has := append(spec.ServerFeatures(), spec.FeatureAgentKeys)
	for _, set := range []string{"offf", "of", "disabled", "2", "none", "o ff", "-", "on off", "оff", "\x1b[2Joff"} {
		for _, args := range [][]string{{"key"}, {"key", "--help"}, {"help", "key"}, {"key", "use", "TOKEN", "--why", "read", "--", "tool"}} {
			got := runKey(t, set, true, has, args...)
			if got.code == 0 || got.found || len(got.reached)+len(got.calls) != 0 || !strings.Contains(got.errOut, "CADENZA_AGENT_KEYS") || !strings.Contains(got.errOut, "on or off") || strings.Contains(got.errOut, "\x1b") {
				t.Errorf("%q, %q: exit %d, reached %q, called %q, %q", set, args, got.code, got.reached, got.calls, got.errOut)
			}
		}
		if other := runKey(t, set, true, has, "--version"); other.code != 0 || other.errOut != "" {
			t.Errorf("%q: another command says %q", set, other.errOut)
		}
	}
}

// Where it is on here and the server can't be asked, the caller hears why, not
// that the word is unknown.
func TestKeySaysWhyTheServerGaveNoAnswer(t *testing.T) {
	var calls []string
	srv := featureServer(t, true, []string{spec.FeatureAgentKeys}, &calls)
	srv.Config.ErrorLog = log.New(io.Discard, "", 0) // it hears of each client that doesn't trust it
	gone := featureServer(t, true, nil, &calls)
	gone.Close()
	for server, says := range map[string]string{srv.URL: "he certificate of " + srv.URL + " isn't trusted", gone.URL: "unreachable"} {
		for set, unknown := range map[string]bool{"on": false, "": false, "off": true} {
			a, stdout, stderr, _ := newHelpApp(t)
			a.HTTP = &http.Client{Transport: &http.Transport{}} // trusts what the system trusts
			a.Getenv = func(k string) string { return map[string]string{"CADENZA_AGENT_KEYS": set}[k] }
			must(t, a.saveConfig(&Config{Server: server}, "machine-key"))
			code := a.Run([]string{"key", "--help"})
			if code == 0 || strings.Contains(stderr.String(), "nknown command") != unknown || !unknown && !strings.Contains(stderr.String(), says) || stdout.Len() != 0 {
				t.Errorf("%s, %q: exit %d, %q", says, set, code, stderr)
			}
		}
	}
}

// Where the two sides have keys of another version, the agent hears which one is
// older, and nothing is asked. With the switch off here the word stays unknown.
func TestKeySaysWhichSideIsOlder(t *testing.T) {
	for feature, says := range map[string]string{"agent-keys": "update the server", "agent-keys-v2": "update the server", "agent-keys-v4": "cadenza upgrade", "agent-keys-v10": "cadenza upgrade"} {
		for _, args := range [][]string{{"key", "status"}, {"key", "use", "TOKEN", "--why", "read", "--", "tool"}} {
			got := runKey(t, "on", true, append(spec.ServerFeatures(), feature), args...)
			if got.code == 0 || got.found || len(got.reached) != 0 || len(got.calls) != 1 || !strings.Contains(got.errOut, says) || strings.Contains(got.errOut, "nknown command") {
				t.Errorf("%s, %q: exit %d, %q, called %q", feature, args, got.code, got.errOut, got.calls)
			}
			if off := runKey(t, "off", true, []string{feature}, args...); !strings.Contains(off.errOut, "nknown command") || len(off.calls) != 0 {
				t.Errorf("%s, off here: %q", feature, off.errOut)
			}
		}
	}
}

// Help is the same whatever the switch says: it names no unfinished command.
func TestHelpDoesNotNameTheKeyCommand(t *testing.T) {
	has := append(spec.ServerFeatures(), spec.FeatureAgentKeys)
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"status", "--help"}, {"completion"}, {"__complete", "ke"}} {
		off, on := runKey(t, "off", true, has, args...), runKey(t, "on", true, has, args...)
		if off.out != on.out || off.errOut != on.errOut || off.code != on.code || len(on.calls)+len(off.calls) != 0 {
			t.Errorf("%q differs: %d %q %q, %d %q %q", args, off.code, off.out, off.errOut, on.code, on.out, on.errOut)
		}
		if strings.Contains(off.out, "cadenza key") || strings.Contains(off.out, "CADENZA_AGENT_KEYS") {
			t.Errorf("%q names it: %s", args, off.out)
		}
	}
}

// Where both sides have it on, the word key runs the command itself.
func TestTheKeyCommandIsConnected(t *testing.T) {
	var calls []string
	srv := featureServer(t, true, []string{spec.FeatureAgentKeys}, &calls)
	a, stdout, stderr, _ := newHelpApp(t)
	a.HTTP = srv.Client()
	a.Getenv = func(k string) string { return map[string]string{"CADENZA_AGENT_KEYS": "on"}[k] }
	if err := a.saveConfig(&Config{Server: srv.URL}, "machine-key"); err != nil {
		t.Fatal(err)
	}
	if code := a.Run([]string{"key", "--help"}); code != 0 || stdout.String() != keyHelp || stderr.Len() != 0 {
		t.Errorf("exit %d, %q, %q", code, stdout, stderr)
	}
	stdout.Reset()
	want := "--why"
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		want = "keys for agents need linux or macos."
	}
	if code := a.Run([]string{"key", "use", "TOKEN", "--", "private-argument"}); code != 3 || strings.Contains(stdout.String()+stderr.String(), "private-argument") || !strings.Contains(strings.ToLower(stderr.String()), want) {
		t.Error("missing reasons must be refused without reproducing arguments")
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
