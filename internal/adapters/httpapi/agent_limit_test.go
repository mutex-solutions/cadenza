package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// One agent session's writes are limited per minute (S-19), counted before
// the body is even read; another session is unaffected, and reads are free.
func TestAgentWritesAreRateLimited(t *testing.T) {
	h := newHarness(t)
	h.Owner(t)
	mk := h.Machine(t, "vm-03")
	loop, _ := h.Session(t, mk, "s-loop")
	other, _ := h.Session(t, mk, "s-other")
	for i := range 600 {
		if code, _ := h.call(t, "POST", "/v1/posts", loop, spec.ShowInput{}, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d writes", i)
		}
	}
	code, e := h.call(t, "POST", "/v1/posts", loop, spec.ShowInput{}, nil)
	if code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Fatalf("write 601: %d %+v", code, e)
	}
	if code, _ := h.call(t, "POST", "/v1/posts", other, spec.ShowInput{}, nil); code == http.StatusTooManyRequests {
		t.Fatal("another session was limited")
	}
	if code, _ := h.call(t, "GET", "/v1/threads", loop, nil, nil); code == http.StatusTooManyRequests {
		t.Fatal("reads were limited")
	}
}
