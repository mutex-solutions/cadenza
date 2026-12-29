package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// One account's small changes share a limit a minute, whichever they are. The
// answer past it says how long to wait and that nothing was done, so the apps
// send the change again by themselves.
func TestAnAccountsSmallWritesShareALimit(t *testing.T) {
	clock := kernel.NewFakeClock(time.Now())
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = clock })
	h.Public(t)
	_, ana := h.Member(t, "ana@example.com", account.RoleMember)
	_, bao := h.Member(t, "bao@example.com", account.RoleMember)
	small := []struct {
		method, path string
		in           any
	}{
		{"POST", "/api/v1/artifacts/t_none/star", nil},
		{"DELETE", "/api/v1/artifacts/t_none/star", nil},
		{"POST", "/api/v1/threads/t_none/status", spec.ThreadStatusInput{Status: "archived"}},
		{"POST", "/api/v1/artifacts/t_none/rename", spec.RenameArtifactInput{Title: "Plan"}},
		{"POST", "/api/v1/threads/t_none/read", nil},
		{"POST", "/api/v1/people", map[string]any{"handle": "!"}},
	}
	for i := range 2400 {
		c := small[i%len(small)]
		if code, e := h.call(t, c.method, c.path, ana, c.in, nil); code == http.StatusTooManyRequests {
			t.Fatalf("%s %s limited after %d changes: %+v", c.method, c.path, i, e)
		}
	}
	for _, c := range small {
		code, e := h.call(t, c.method, c.path, ana, c.in, nil)
		if code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 || e.Reason != kernel.ReasonWait {
			t.Errorf("%s %s after 2,400 changes: %d %+v", c.method, c.path, code, e)
		}
	}
	// Undo has a short time to work in, and whoever sees somebody else in the
	// account has to be able to sign them out.
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/artifacts/t_none/restore"},
		{"POST", "/api/v1/shared/cp_none/undo"},
		{"POST", "/api/v1/access-requests/ar_none/undo"},
		{"DELETE", "/api/v1/auth/devices/d_none"},
		{"DELETE", "/api/v1/machines/m_none"},
		{"GET", "/api/v1/threads"},
	} {
		if code, _ := h.call(t, c.method, c.path, ana, nil, nil); code == http.StatusTooManyRequests {
			t.Errorf("%s %s was limited", c.method, c.path)
		}
	}
	if code, _ := h.call(t, "POST", "/api/v1/threads/t_none/read", bao, nil, nil); code == http.StatusTooManyRequests {
		t.Error("another account was limited")
	}
	clock.Advance(time.Minute)
	if code, _ := h.call(t, "POST", "/api/v1/threads/t_none/read", ana, nil, nil); code == http.StatusTooManyRequests {
		t.Error("still limited a minute later")
	}
}

// The benchmark's throwaway server measures writes in bulk.
func TestAnAccountsWriteLimitGoesWithTheAgents(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.AgentWritesPerMinute = -1 })
	_, owner := h.Owner(t)
	for i := range 2500 {
		if code, _ := h.call(t, "POST", "/api/v1/threads/t_none/read", owner, nil, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d writes with the limit off", i)
		}
	}
}
