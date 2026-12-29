package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// One agent session's writes are limited per minute, counted before
// the body is even read; another session is unaffected, and reads are free.
func TestAgentWritesAreRateLimited(t *testing.T) {
	h := newHarness(t)
	h.Owner(t)
	mk := h.Machine(t, "vm-03")
	loop, _ := h.Session(t, mk, "s-loop")
	other, _ := h.Session(t, mk, "s-other")
	for i := range 600 {
		if code, _ := h.call(t, "POST", "/api/v1/posts", loop, spec.ShowInput{}, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d writes", i)
		}
	}
	code, e := h.call(t, "POST", "/api/v1/posts", loop, spec.ShowInput{}, nil)
	if code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Fatalf("write 601: %d %+v", code, e)
	}
	if code, _ := h.call(t, "POST", "/api/v1/posts", other, spec.ShowInput{}, nil); code == http.StatusTooManyRequests {
		t.Fatal("another session was limited")
	}
	if code, _ := h.call(t, "GET", "/api/v1/threads", loop, nil, nil); code == http.StatusTooManyRequests {
		t.Fatal("reads were limited")
	}
}

// The limit can be set per server: lower for a test, or off for the
// benchmark's throwaway server, which measures writes in bulk.
func TestAgentWriteLimitIsConfigurable(t *testing.T) {
	low := newHarnessWith(t, func(d *httpapi.Deps) { d.AgentWritesPerMinute = 3 })
	low.Owner(t)
	s, _ := low.Session(t, low.Machine(t, "vm-1"), "s-1")
	for range 3 {
		low.call(t, "POST", "/api/v1/posts", s, spec.ShowInput{}, nil)
	}
	if code, _ := low.call(t, "POST", "/api/v1/posts", s, spec.ShowInput{}, nil); code != http.StatusTooManyRequests {
		t.Fatalf("write 4 of 3: %d", code)
	}
	off := newHarnessWith(t, func(d *httpapi.Deps) { d.AgentWritesPerMinute = -1 })
	_, owner := off.Owner(t)
	s, _ = off.Session(t, off.Machine(t, "vm-1"), "s-1")
	for i := range 700 {
		if code, _ := off.call(t, "POST", "/api/v1/posts", s, spec.ShowInput{}, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d writes with the limit off", i)
		}
		if code, _ := off.call(t, "POST", "/api/v1/drafts", owner, spec.DraftInput{BaseVersion: -1}, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d draft saves with the limit off", i)
		}
	}
}

// Test notifications post to addresses the account chose, so each account
// gets a few a minute.
func TestNotificationTestIsRateLimited(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	for i := range 5 {
		if code, _ := h.call(t, "POST", "/api/v1/notifications/test", owner, nil, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d tests", i)
		}
	}
	code, e := h.call(t, "POST", "/api/v1/notifications/test", owner, nil, nil)
	if code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Fatalf("test 6: %d %+v", code, e)
	}
	if code, _ := h.call(t, "GET", "/api/v1/notifications", owner, nil, nil); code == http.StatusTooManyRequests {
		t.Fatal("other calls were limited")
	}
}

// Registering a device writes a row and turns another off. Every device an
// account may have can do it at once; a loop can't.
func TestDeviceRegisterIsRateLimited(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	register := func() int {
		code, _ := h.call(t, "POST", "/api/v1/devices", owner, spec.DeviceInput{}, nil)
		return code
	}
	for i := range 30 {
		if register() == http.StatusTooManyRequests {
			t.Fatalf("limited after %d registrations", i)
		}
	}
	if code := register(); code != http.StatusTooManyRequests {
		t.Fatalf("registration 31: %d", code)
	}
}

// Starting a connection asks an address the account chose and keeps the
// answer for a while, so each account gets a few a minute.
func TestStartingConnectionsIsRateLimited(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	notAnAddress := spec.ConnectionStartInput{URL: "ftp://source.example"} // refused before any call goes out
	for i := range 10 {
		if code, _ := h.call(t, "POST", "/api/v1/connections", owner, notAnAddress, nil); code == http.StatusTooManyRequests {
			t.Fatalf("limited after %d starts", i)
		}
	}
	code, e := h.call(t, "POST", "/api/v1/connections", owner, notAnAddress, nil)
	if code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Fatalf("start 11: %d %+v", code, e)
	}
	if code, _ := h.call(t, "GET", "/api/v1/share-hosts", owner, nil, nil); code == http.StatusTooManyRequests {
		t.Fatal("other calls were limited")
	}
}

// Saving a note reads its texts and files, also when the save is refused. Two
// people who each write in two windows, each saving once a second, never meet
// the limit; a loop does, and is told how long to wait.
func TestNoteSavesAreRateLimited(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, ana := h.Member(t, "ana@example.com", account.RoleMember)
	_, bao := h.Member(t, "bao@example.com", account.RoleMember)
	save := func(who string) (int, spec.ErrorBody) {
		return h.call(t, "POST", "/api/v1/artifacts/t_none/note", who, spec.NoteSaveInput{BaseVersion: 1, Body: "x"}, nil)
	}
	for range 60 {
		for _, who := range []string{ana, ana, bao, bao} {
			if code, e := save(who); code != http.StatusNotFound {
				t.Fatalf("a save of a note that isn't theirs: %d %+v", code, e)
			}
		}
	}
	for range 120 {
		save(ana)
	}
	if code, e := save(ana); code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Errorf("save 241 of one account: %d %+v", code, e)
	}
	if code, _ := save(bao); code != http.StatusNotFound {
		t.Errorf("another account's save: %d", code)
	}
	if code, _ := h.call(t, "GET", "/api/v1/drafts", ana, nil, nil); code != http.StatusOK {
		t.Errorf("another call of the account: %d", code)
	}
}

// Eight editors that save as fast as they can never meet the limit; a loop
// does, also with saves that are refused, and is told how long to wait.
func TestDraftSavesAreRateLimited(t *testing.T) {
	env := testkit.New(t)
	h := harnessFor(t, env, func(d *httpapi.Deps) { d.Clock = env.Clock })
	h.Public(t)
	_, ana := h.Member(t, "ana@example.com", account.RoleMember)
	_, bao := h.Member(t, "bao@example.com", account.RoleMember)
	var d spec.DraftOutput
	if code, e := h.call(t, "POST", "/api/v1/drafts", ana, spec.DraftInput{Title: "Plan", Body: "x"}, &d); code >= 300 {
		t.Fatalf("the first save: %d %+v", code, e)
	}
	stale := d.Revision + 7
	save := func(who string) (int, spec.ErrorBody) {
		return h.call(t, "POST", "/api/v1/drafts", who, spec.DraftInput{ID: d.ID, Title: "Plan", Body: "y", Revision: &stale}, nil)
	}
	for i := range 599 {
		if code, e := save(ana); code != http.StatusConflict {
			t.Fatalf("save %d: %d %+v", i+2, code, e)
		}
	}
	if code, e := save(ana); code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Errorf("save 601 of one account: %d %+v", code, e)
	}
	if code, _ := save(bao); code != http.StatusNotFound {
		t.Errorf("another account's save: %d", code)
	}
	if code, _ := h.call(t, "GET", "/api/v1/drafts/"+d.ID, ana, nil, nil); code != http.StatusOK {
		t.Errorf("reading the draft: %d", code)
	}
	h.Clock.Advance(time.Minute)
	if code, _ := save(ana); code != http.StatusConflict {
		t.Errorf("a minute later: %d", code)
	}
}

// Only a search in the drafts counts: the list of them, which the apps load
// again after every change, does not.
func TestDraftSearchesAreRateLimited(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	drafts := func(q string) (int, spec.ErrorBody) { return h.call(t, "GET", "/api/v1/drafts"+q, owner, nil, nil) }
	for i := range 240 {
		if code, _ := drafts("?q=plan"); code != http.StatusOK {
			t.Fatalf("search %d: %d", i+1, code)
		}
	}
	if code, e := drafts("?q=plan"); code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
		t.Errorf("search 241: %d %+v", code, e)
	}
	for _, q := range []string{"", "?q=", "?q=+"} {
		if code, _ := drafts(q); code != http.StatusOK {
			t.Errorf("the list with %q: %d", q, code)
		}
	}
}
