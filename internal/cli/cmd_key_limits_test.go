//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestKeyLimitsSayWhatToDo(t *testing.T) {
	a, _, out, dir := newHelpApp(t)
	_ = a.cmdKey(t.Context(), []string{"run", "JOB", "--", "tool", strings.Repeat("x", 8193)})
	if !strings.Contains(out.String(), "8192 bytes") {
		t.Error(out.String())
	}
	out.Reset()
	a.keys.on = true
	a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"90"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	k := keyAgent{a: a, path: filepath.Join(dir, "job"), c: &client{a: a, server: "https://example.test"}}
	_, _ = k.reconcile(t.Context(), keyArgs{}, nil, false)
	if !strings.Contains(out.String(), "too_many") || !strings.Contains(out.String(), "1m30s") {
		t.Error(out.String())
	}
}

func tooMany() *http.Response {
	return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"90"}}, Body: io.NopCloser(strings.NewReader(""))}
}

// Pairing, asking how that stands and the first call of every command hear of
// the server's limit, not that the server is away.
func TestKeyPairingAtTheLimitSaysHowLong(t *testing.T) {
	a, _, out, _ := newHelpApp(t)
	a.keys.on = true
	must(t, a.saveConfig(&Config{Server: "https://example.test", MachineID: "machine"}, "machine-key"))
	for _, c := range []struct {
		path string
		args []string
	}{
		{"/key-context", []string{"pair"}}, {"/key-helpers", []string{"pair"}}, {"/key-status", []string{"status"}},
		{"/sessions", []string{"use", "TOKEN", "--why", "read", "--session", "new", "--", emptyProgram}},
	} {
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, c.path) {
				return tooMany(), nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"server":"https://example.test","account":"account","machine":"machine"}`))}, nil
		})}
		out.Reset()
		_ = a.cmdKey(t.Context(), c.args)
		if got := out.String(); !strings.Contains(got, "too_many") || !strings.Contains(got, "1m30s") {
			t.Errorf("%s, %s at its limit: %q", c.args[0], c.path, got)
		}
	}
}

// A sandbox may keep cadenza from its own folder, or from what is in it.
func TestKeyNamesTheFolderItCantUse(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write everywhere")
	}
	c := w.Context{Server: "https://example.test", Account: "account", Machine: "machine"}
	for name, shut := range map[string]func(top, own string) error{
		"it can't be made": func(top, _ string) error { return os.Chmod(top, 0o500) }, //nolint:gosec // a folder
		"nor what it holds": func(_, own string) error {
			return errors.Join(os.Mkdir(own, 0o700), os.WriteFile(filepath.Join(own, keylocal.IdentityFile), nil, 0))
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, _, out, dir := newHelpApp(t)
			a.ConfigDir = dir
			top := filepath.Join(dir, "agents")
			own := filepath.Join(top, keyHash(c.Server, c.Account, c.Machine))
			must(t, os.MkdirAll(top, 0o700))
			must(t, shut(top, own))
			t.Cleanup(func() { _ = os.Chmod(top, 0o700) }) //nolint:gosec // a folder
			if k, err := a.localIdentity(c, "machine-key"); k != nil || err == nil {
				t.Error("it went on")
			}
			if got := out.String(); !strings.Contains(got, "no key: folder.") || !strings.Contains(got, own) {
				t.Errorf("%q", got)
			}
		})
	}
}

// While the person thinks, the server may have no room for the question how it
// stands. That is no end: it is put again once there is room.
func TestKeyWaitsWhereTheServerHasNoRoomForTheQuestion(t *testing.T) {
	h, _ := testKeeper(t)
	clock := &keySleep{since: time.Hour}
	h.clock, h.plan.Deadline = clock, 600
	h.a.Sleep = func(_ context.Context, d time.Duration) error { clock.since += d; return nil }
	var asked []time.Duration
	h.a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/"+w.OpCheck) {
			t.Errorf("called %s", r.URL.Path)
		}
		if asked = append(asked, clock.since-time.Hour); len(asked) == 1 {
			return tooMany(), nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"kr_local","state":"closed","result":"refused"}`))}, nil
	})}
	sender, _ := testKeySocket(t)
	if got := h.poll(t.Context(), sender, clock.since, nil, nil); got != w.Refused || !slices.Equal(asked, []time.Duration{0, 90 * time.Second}) {
		t.Errorf("%q, asked after %v", got, asked)
	}
}

// A key has only so many starts. The agent hears of that limit, and of a wrong
// clock, not that the server is away; and nothing is reported of such a start.
func TestKeyThatStartedAsOftenAsItMaySaysSo(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.duration = w.QuarterHour
	run(0, "ask", "JOB", "--for", "15m", "--why", "read", "--", emptyProgram)
	for reason, want := range map[string]string{kernel.ReasonStartLimit: "no key: limit. ", kernel.ReasonStale: "no key: stale. "} {
		f.Lock()
		f.mode, f.reports = "conflict "+reason, nil
		f.Unlock()
		if got := run(3, "run", "JOB", "--", emptyProgram); !strings.Contains(got, want) {
			t.Errorf("%s: %q", reason, got)
		}
		f.Lock()
		if len(f.reports) != 0 {
			t.Errorf("%s: reports %q", reason, f.reports)
		}
		f.Unlock()
	}
}

// A start the server had no room for: the agent hears how long to wait, from a
// server and from what stands before one. Nothing is reported of it, for the
// server never saw it.
func TestKeyStartAtTheLimitSaysHowLong(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.duration = w.QuarterHour
	f.mode = "start limit"
	got := run(3, "ask", "JOB", "--for", "15m", "--why", "read", "--", emptyProgram)
	if !strings.Contains(got, "no key: "+kernel.ReasonTooMany) || !strings.Contains(got, "1m30s") {
		t.Errorf("first command: %q", got)
	}
	if got := run(3, "run", "JOB", "--", emptyProgram); !strings.Contains(got, "no key: "+kernel.ReasonTooMany) || !strings.Contains(got, "1m30s") {
		t.Errorf("a later one: %q", got)
	}
	f.Lock()
	if len(f.reports) != 0 || len(f.ends) != 0 {
		t.Errorf("reports %q, ends %q", f.reports, f.ends)
	}
	f.mode = ""
	f.Unlock()
	run(0, "run", "JOB", "--", emptyProgram)
}

// A key for once is gone with its command, and its name is free again.
func TestKeyForOnceAtTheLimitEnds(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.mode = "start limit"
	if got := run(3, "use", "ONE", "--why", "read", "--", emptyProgram); !strings.Contains(got, "no key: "+kernel.ReasonTooMany) {
		t.Errorf("once: %q", got)
	}
	for f.Lock(); len(f.ends) == 0 && t.Context().Err() == nil; f.Lock() {
		f.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	defer f.Unlock()
	if !slices.Equal(f.ends, []string{w.EndLost}) || len(f.reports) != 0 {
		t.Errorf("once: ends %q, reports %q", f.ends, f.reports)
	}
}

// What the agent wrote may be no request: then nobody was asked, so nobody refused.
func TestKeyOnlyWhatFitsIsAsked(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.Lock()
	f.mode = "refused"
	f.Unlock()
	long := strings.Repeat("N", 64)
	if got := run(3, "use", long, "--why", strings.Repeat("a", 200), "--", "/bin/sh"); !strings.Contains(got, "no key: refused") || !strings.Contains(got, "/settings/agent-keys/") {
		t.Errorf("the longest that fits: %q", got)
	}
	for _, args := range [][]string{{long + "N", "read"}, {long, strings.Repeat("a", 201)}, {long, "read\u202e"}} {
		if got := run(3, "use", args[0], "--why", args[1], "--", "/bin/sh"); !strings.Contains(got, "Check the command and --why.") || strings.Contains(got, "refused") {
			t.Errorf("%q: %q", args, got)
		}
	}
}

// Where nobody can be asked, the agent hears which part is to blame. The command
// and the reason are none of it here.
func TestKeySaysWhichPartDoesNotFit(t *testing.T) {
	const marks = "\u0301\u0302"
	f, run, dir := newKeyRunner(t)
	a := NewApp("test")
	a.ConfigDir = dir
	must(t, a.saveSessionKey(f.server, marks, "thread", "session-key"))
	f.mode = "refused"
	// size is of the command with the ends of its three words, as it is counted.
	size := func(letter string, n int) []string {
		return []string{"--", "/bin/sh", "-c", strings.Repeat(letter, n-12)}
	}
	many := func(n int, flag, value string) (all []string) {
		for i := range n {
			all = append(all, flag, fmt.Sprintf(value, i))
		}
		return append(all, "--", "/bin/sh")
	}
	const asked = "no key: refused"
	for name, c := range map[string]struct {
		agent string
		args  []string
		says  string
	}{
		"16 variables":           {"", many(16, "--env", "V%d_TOKEN=x"), asked},
		"17 variables":           {"", many(17, "--env", "V%d_TOKEN=x"), "--env can add 16 variables at most, and these are 17."},
		"8 fields":               {"", many(8, "--field", "other:V%d"), asked},
		"9 fields":               {"", many(9, "--field", "other:V%d"), "A request can have 8 fields at most, and these are 9."},
		"a label of marks":       {"", many(1, "--field", "other:V%d:"+marks), "A label of --field can't stand on the card"},
		"an agent of marks":      {marks, many(0, "", ""), "This agent's name can't stand on the card"},
		"8192 bytes":             {"", size("a", 8192), asked},
		"8193 bytes":             {"", size("a", 8193), "can have at most 8192 bytes"},
		"8192 bytes, all quotes": {"", size(`"`, 8192), "The whole request can have 16384 bytes at most"},
	} {
		f.Lock()
		f.plan, f.env = w.Request{}, nil
		if c.agent != "" {
			f.env = []string{"CADENZA_AGENT=" + c.agent}
		}
		f.Unlock()
		got := run(3, slices.Concat([]string{"use", "JOB", "--why", "read"}, c.args)...)
		if !strings.Contains(got, c.says) || strings.Contains(got, "Check the command and --why") || c.says != asked && strings.Contains(got, "/settings/agent-keys/") {
			t.Errorf("%s: %q", name, got)
		}
	}
}
