package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An account that holds as many calls open as it may is told when to ask
// again. Calls that answer at once still work, and so do other accounts.
func TestOneAccountHoldsOnlySoManyCallsOpen(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Public(t)
	member, memberToken := h.Member(t, "mai@acme.dev", account.RoleMember)
	key, _ := h.Session(t, h.Machine(t, "vm-03"), "s-1")
	var asked spec.AskOutput
	h.mustCall(t, "POST", "/api/v1/questions", key, spec.AskInput{Text: "Ship it?", Why: "test", IfYes: "go", IfNo: "wait", RetryID: "q1"}, &asked)

	var leave func()
	for {
		l, err := h.API.HoldOpen(owner)
		if kernel.Is(err, kernel.KindRateLimited) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		leave = l
	}
	wait := "/api/v1/questions/" + asked.QuestionID + "/wait"
	for path, token := range map[string]string{"/api/v1/events/stream": token, wait + "?timeout=20": key} {
		if code, retry := h.openCall(t, path, token); code != http.StatusTooManyRequests || retry == "" {
			t.Errorf("%s past the limit: %d, Retry-After %q", path, code, retry)
		}
	}
	h.mustCall(t, "GET", wait+"?timeout=0", key, nil, nil)
	h.mustCall(t, "GET", "/api/v1/events", token, nil, nil)
	h.mustCall(t, "GET", "/api/v1/events", memberToken, nil, nil)
	if _, err := h.API.HoldOpen(member); err != nil {
		t.Errorf("another account: %v", err)
	}
	leave()
	h.mustCall(t, "GET", wait+"?timeout=1", key, nil, nil)
}

// openCall opens a stream or a wait and answers with the status and the
// Retry-After it starts with, without reading a stream that is let in.
func (h *harness) openCall(t *testing.T, path, token string) (code int, retryAfter string) {
	t.Helper()
	c, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(c, http.MethodGet, h.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	defer res.Body.Close()
	return res.StatusCode, res.Header.Get("Retry-After")
}

// A stream that ends gives its place back, and what was refused is counted.
// The streams here are real connections, as many as one account may hold.
func TestAStreamThatEndsGivesItsPlaceBack(t *testing.T) {
	h := newHarness(t)
	_, token := h.Public(t)
	open := func() (code int, end func()) {
		c, cancel := context.WithCancel(t.Context())
		req, err := http.NewRequestWithContext(c, http.MethodGet, h.srv.URL+"/api/v1/events/stream", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, func() { cancel(); res.Body.Close() }
	}
	var ends []func()
	for {
		code, end := open()
		ends = append(ends, end)
		if code == http.StatusTooManyRequests {
			break
		}
		if code != http.StatusOK || len(ends) > 1000 {
			t.Fatalf("stream %d: %d", len(ends), code)
		}
	}
	if n := h.API.OpenCallsRefused(); n != 1 {
		t.Fatalf("%d refused calls counted, want 1", n)
	}
	held := len(ends) - 1
	ends[0]()
	// The server sees the client leave a moment later, so ask until it has.
	for deadline := time.Now().Add(10 * time.Second); ; {
		code, end := open()
		ends = append(ends, end)
		if code == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a stream after one of %d ended: %d", held, code)
		}
	}
	for _, end := range ends[1:] {
		end()
	}
}
