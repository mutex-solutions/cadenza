package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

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
	f.handle("GET /v1/questions/q_1/wait", func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			writeFakeError(w, http.StatusServiceUnavailable, "unavailable", "server restarting", "")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
			Answer: &spec.Response{ID: "r_1", Kind: spec.ReplyAnswer, Text: "ship it"}})
	})
	f.answer("POST /v1/responses/ack", map[string]bool{"ok": true})

	out, errOut, code := h.run("wait", "q_1", "--timeout", "10s")
	if code != spec.ExitAnswered || !strings.Contains(out, "ship it") {
		t.Fatalf("wait must recover: exit %d %q %s", code, out, errOut)
	}
	if calls.Load() != 2 || len(h.sleeps) != 1 || h.sleeps[0] != waitRetryInitial {
		t.Fatalf("calls %d sleeps %v", calls.Load(), h.sleeps)
	}
}

// A permanent error such as an unknown question is returned at once.
func TestWaitDoesNotRetryPermanentErrors(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.refuse("GET /v1/questions/q_missing/wait", http.StatusNotFound, "not_found", "question q_missing not found", "check the id")
	_, errOut, code := h.run("wait", "q_missing", "--timeout", "10s")
	if code != spec.ExitError || !strings.Contains(errOut, "not_found") || f.called("GET /v1/questions/q_missing/wait") != 1 || len(h.sleeps) != 0 {
		t.Fatalf("permanent error retried: exit %d calls %d sleeps %v %s", code, f.called("GET /v1/questions/q_missing/wait"), h.sleeps, errOut)
	}
}

func TestNewAppSetsHTTPTimeout(t *testing.T) {
	a := NewApp("test")
	if a.HTTP == nil || a.HTTP.Timeout <= serverWait {
		t.Fatalf("HTTP client timeout must outlast a wait poll, got %v", a.HTTP.Timeout)
	}
}
