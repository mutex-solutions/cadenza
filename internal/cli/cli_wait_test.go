package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func (h *cliHarness) pair(server string) {
	h.t.Helper()
	a := h.app(io.Discard, io.Discard)
	if err := a.saveConfig(&Config{Server: server, MachineName: "vm-03"}, "machine-key"); err != nil {
		h.t.Fatal(err)
	}
	if err := a.saveSessionKey(server, "claude-code", "sess-1", "session-key"); err != nil {
		h.t.Fatal(err)
	}
}

// One failed poll during a server restart is retried with backoff instead of
// ending the wait with exit 5.
func TestWaitRetriesTransientPollErrors(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	var calls atomic.Int32
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			writeFakeError(w, http.StatusServiceUnavailable, "unavailable", "server restarting", "")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
			Answer: &spec.Response{ID: "r_1", Kind: spec.ReplyAnswer, Text: "ship it"}})
	})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})

	out, errOut, code := h.run("wait", "q_1", "--timeout", "10s")
	if code != spec.ExitAnswered || !strings.Contains(out, "ship it") {
		t.Fatalf("wait must recover: exit %d %q %s", code, out, errOut)
	}
	if calls.Load() != 2 || len(h.sleeps) != 1 || h.sleeps[0] != waitRetryInitial {
		t.Fatalf("calls %d sleeps %v", calls.Load(), h.sleeps)
	}
	if !strings.Contains(errOut, "wait poll failed") || !strings.Contains(errOut, "retrying") {
		t.Fatalf("wait must print a notice on the first failure: %q", errOut)
	}
}

// A server that takes no more waits for now is asked again when it says, for
// as long as the wait lasts: more often than an unreachable one is.
func TestWaitAsksAgainWhenTheServerIsFull(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	const full = waitMaxFailures + 2
	for route, c := range map[string]struct {
		id  string
		out any
	}{
		"GET /api/v1/questions/q_1/wait":         {"q_1", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionDismissed}},
		"GET /api/v1/publish-requests/pr_1/wait": {"pr_1", spec.AgentShareOutput{RequestID: "pr_1", Status: spec.ShareDenied}},
	} {
		h.sleeps = nil
		var calls atomic.Int32
		f.handle(route, func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) <= full {
				w.Header().Set("Retry-After", "10")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(c.out)
		})
		_, errOut, code := h.run("wait", c.id, "--timeout", "10m")
		if code != spec.ExitDismissed || strings.Count(errOut, "retrying") != 1 {
			t.Fatalf("%s: exit %d %s", route, code, errOut)
		}
		if len(h.sleeps) != full || slices.Min(h.sleeps) != 10*time.Second || slices.Max(h.sleeps) != 10*time.Second {
			t.Fatalf("%s: sleeps %v, want %d of 10 s", route, h.sleeps, full)
		}
	}
}

// Consecutive transient failures are capped and announced on stderr.
func TestWaitStopsAfterConsecutiveFailures(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.refuse("GET /api/v1/questions/q_1/wait", http.StatusServiceUnavailable, "unavailable", "server down", "")
	_, errOut, code := h.run("wait", "q_1", "--timeout", "10m")
	if code != spec.ExitUnreachable {
		t.Fatalf("exit %d %s", code, errOut)
	}
	if got := f.called("GET /api/v1/questions/q_1/wait"); got != waitMaxFailures {
		t.Fatalf("calls %d, want %d", got, waitMaxFailures)
	}
	if len(h.sleeps) != waitMaxFailures-1 {
		t.Fatalf("sleeps %v", h.sleeps)
	}
	if strings.Count(errOut, "retrying") != 1 || !strings.Contains(errOut, "wait poll failed") {
		t.Fatalf("stderr notice: %q", errOut)
	}
}

// wait with a share request's id gives the owner's answer: the link when
// allowed, exit 3 when not, exit 2 while it still waits.
func TestWaitAnswersAShareRequest(t *testing.T) {
	for _, c := range []struct {
		out  spec.AgentShareOutput
		code int
		want string
	}{
		{spec.AgentShareOutput{Status: spec.SharePublished, RequestID: "pr_1", Link: "https://hosted.test/p/abc"}, spec.ExitAnswered, "https://hosted.test/p/abc"},
		{spec.AgentShareOutput{Status: spec.CopySent, RequestID: "pr_1"}, spec.ExitAnswered, spec.CopySent},
		{spec.AgentShareOutput{Status: spec.ShareDenied, RequestID: "pr_1"}, spec.ExitDismissed, spec.ShareDenied},
		{spec.AgentShareOutput{Status: spec.ShareWaiting, RequestID: "pr_1"}, spec.ExitStillOpen, spec.ShareWaiting},
	} {
		h := newCLIHarness(t)
		f := newFakeAPI(t)
		h.pair(f.srv.URL)
		f.answer("GET /api/v1/publish-requests/pr_1/wait", c.out)
		out, errOut, code := h.run("wait", "pr_1", "--timeout", "0s")
		if code != c.code || !strings.Contains(out, c.want) {
			t.Fatalf("%s: exit %d, want %d: %q %s", c.out.Status, code, c.code, out, errOut)
		}
		if f.called("GET /api/v1/questions/pr_1/wait") != 0 {
			t.Fatalf("%s: a share request is not a question", c.out.Status)
		}
	}
}

// --reason reaches the server with secrets redacted; without the flag the
// field is left out, so a server that doesn't know it sees the same call.
func TestShareSendsItsReason(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	const route = "POST /api/v1/artifacts/t_1/share"
	f.answer(route, spec.AgentShareOutput{Status: spec.ShareWaiting, RequestID: "pr_1"})
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	if _, errOut, code := h.run("share", "t_1", "--to", "Mutex", "--reason", "finance asked "+secret); code != spec.ExitWaiting {
		t.Fatalf("exit %d %s", code, errOut)
	}
	var in map[string]any
	f.body(route, &in)
	if got, _ := in["reason"].(string); !strings.HasPrefix(got, "finance asked ") || strings.Contains(got, secret) {
		t.Fatalf("sent %v", in)
	}
	h.run("share", "t_1", "--to", "Mutex")
	in = nil
	f.body(route, &in)
	if _, there := in["reason"]; there {
		t.Fatalf("no reason, yet sent %v", in)
	}
}

// A permanent error such as an unknown question is returned at once, with the
// exit code for what is not found.
func TestWaitDoesNotRetryPermanentErrors(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.refuse("GET /api/v1/questions/q_missing/wait", http.StatusNotFound, "not_found", "question q_missing not found", "check the id")
	_, errOut, code := h.run("wait", "q_missing", "--timeout", "10s")
	if code != spec.ExitNotAllowed || !strings.Contains(errOut, "not_found") || f.called("GET /api/v1/questions/q_missing/wait") != 1 || len(h.sleeps) != 0 {
		t.Fatalf("permanent error retried: exit %d calls %d sleeps %v %s", code, f.called("GET /api/v1/questions/q_missing/wait"), h.sleeps, errOut)
	}
}

// A plain non-JSON 4xx (wrong URL or a proxy) is not a transient server error.
func TestWaitDoesNotRetryNonJSON404(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	_, errOut, code := h.run("wait", "q_1", "--timeout", "10s")
	if code != spec.ExitError || f.called("GET /api/v1/questions/q_1/wait") != 1 || len(h.sleeps) != 0 ||
		!strings.Contains(errOut, "not a Cadenza error") {
		t.Fatalf("non-JSON 404: exit %d calls %d sleeps %v %s", code, f.called("GET /api/v1/questions/q_1/wait"), h.sleeps, errOut)
	}
}

// A server up to v0.3.1 ends a held call with an empty 200 when it stops.
// That is no answer: every wait asks again and none exits as if answered.
func TestWaitsAskAgainAfterAnEmptyAnswer(t *testing.T) {
	for _, c := range []struct {
		args []string
		path string
		then any
		code int
	}{
		{[]string{"wait", "q_1"}, "/api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionDismissed}, spec.ExitDismissed},
		{[]string{"wait", "pr_1"}, "/api/v1/publish-requests/pr_1/wait", spec.AgentShareOutput{RequestID: "pr_1", Status: spec.ShareDenied}, spec.ExitDismissed},
		{[]string{"open", openID, "--wait"}, "/api/v1/access-requests/ar_1/wait", spec.OpenRequestOutput{RequestID: "ar_1", Status: spec.OpenExpired}, spec.ExitNotAllowed},
	} {
		h := newCLIHarness(t)
		f := newFakeAPI(t)
		h.pair(f.srv.URL)
		askOnly(f)
		var calls atomic.Int32
		f.handle("GET "+c.path, func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) > 1 {
				_ = json.NewEncoder(w).Encode(c.then)
			}
		})
		out, errOut, code := h.run(append(c.args, "--timeout", "10s")...)
		if code != c.code || calls.Load() != 2 || strings.Contains(out, `"status":""`) {
			t.Errorf("%v: exit %d after %d calls, want %d after 2: %s %s", c.args, code, calls.Load(), c.code, out, errOut)
		}
		// A server that never answers is unreachable, not done.
		f.handle("GET "+c.path, func(http.ResponseWriter, *http.Request) {})
		if out, _, code := h.run(append(c.args, "--timeout", "10s")...); code != spec.ExitUnreachable {
			t.Errorf("%v with no answer at all: exit %d, want %d: %s", c.args, code, spec.ExitUnreachable, out)
		}
	}
}

// open --wait uses the same retry policy as wait.
func TestOpenWaitRetriesTransientPollErrors(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	path := "/api/v1/artifacts/" + openID
	f.refuse("GET "+path, http.StatusForbidden, "forbidden", "not readable", "ask")
	f.answer("POST "+path+"/request", spec.OpenRequestOutput{Status: spec.OpenWaiting, RequestID: "ar_1"})
	var calls atomic.Int32
	f.handle("GET /api/v1/access-requests/ar_1/wait", func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			writeFakeError(w, http.StatusServiceUnavailable, "unavailable", "restarting", "")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.OpenRequestOutput{Status: spec.OpenExpired, RequestID: "ar_1"})
	})
	out, errOut, code := h.run("open", openID, "--wait", "--timeout", "10s")
	if code != spec.ExitNotAllowed || !strings.Contains(out, `"status":"expired"`) {
		t.Fatalf("open wait: exit %d %q %s", code, out, errOut)
	}
	if calls.Load() != 2 || len(h.sleeps) != 1 || !strings.Contains(errOut, "open wait poll failed") {
		t.Fatalf("open wait retry: calls %d sleeps %v %q", calls.Load(), h.sleeps, errOut)
	}
}

// The HTTP client has no total timeout (large transfers must not be cut
// off), but its transport has dial/TLS/header timeouts.
func TestNewAppSetsHTTPTimeout(t *testing.T) {
	a := NewApp("test")
	if a.HTTP == nil || a.HTTP.Timeout != 0 {
		t.Fatalf("client total timeout must be zero, got %v", a.HTTP)
	}
	tr, ok := a.HTTP.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport is %T", a.HTTP.Transport)
	}
	if tr.DialContext == nil || tr.TLSHandshakeTimeout <= 0 || tr.ResponseHeaderTimeout <= serverWait {
		t.Fatalf("transport timeouts missing: %+v", tr)
	}
}

// JSON calls carry a per-call deadline; file transfers carry none.
func TestJSONCallsHaveDeadlineButFileTransfersDoNot(t *testing.T) {
	rt := &deadlineRecorder{body: "{}"}
	app := &App{JSON: true, HTTP: &http.Client{Transport: rt}, Version: "0.1.0", Sleep: func(context.Context, time.Duration) error { return nil }}
	var v spec.Version
	if err := app.do(context.Background(), "https://cadenza.test", "version", nil, nil, "", nil, &v); err != nil {
		t.Fatal(err)
	}
	if !rt.deadlines[0] {
		t.Fatal("a JSON call must carry a per-call deadline")
	}
	rt.body = "bytes"
	c := &client{a: app}
	if err := c.put(context.Background(), spec.Upload{URL: "https://blob.test/x", SHA256: "abc"},
		func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("data")), nil }, 4); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app.Cwd = dir // downloads are written only under the working directory
	if _, err := app.download(context.Background(), "https://blob.test/y", dir, "f.txt"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "f.txt")); err != nil || string(b) != "bytes" {
		t.Fatalf("download %q %v", b, err)
	}
	if len(rt.deadlines) != 3 || rt.deadlines[1] || rt.deadlines[2] {
		t.Fatalf("file transfers must have no total deadline: %v", rt.deadlines)
	}
}

type deadlineRecorder struct {
	body      string
	deadlines []bool
}

func (d *deadlineRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	_, ok := req.Context().Deadline()
	d.deadlines = append(d.deadlines, ok)
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(d.body)), Request: req}, nil
}

// A share request that is not there, or not this session's, ends wait like
// a question that is not there.
func TestWaitOnAnUnknownShareRequest(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.refuse("GET /api/v1/publish-requests/pr_missing/wait", http.StatusNotFound, "not_found", "request pr_missing not found", "")
	if _, errOut, code := h.run("wait", "pr_missing"); code != spec.ExitNotAllowed || !strings.Contains(errOut, "not_found") {
		t.Fatalf("exit %d, want %d: %s", code, spec.ExitNotAllowed, errOut)
	}
}
