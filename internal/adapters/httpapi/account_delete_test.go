package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Deleting your own account needs a sign-in from the last 10 minutes and the
// typed address; afterwards its token works no more and the cookie is gone.
func TestDeleteOwnAccountOverHTTP(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, stale := h.Member(t, "old@example.com", account.RoleMember)
	h.Clock.Advance(11 * time.Minute)
	if code, e := h.call(t, "POST", "/api/v1/account/delete", stale, spec.AccountDeleteInput{Confirm: "old@example.com"}, nil); code != http.StatusForbidden || e.Fix == "" {
		t.Fatalf("a stale sign-in: %d %+v", code, e)
	}
	_, fresh := h.Member(t, "mai@example.com", account.RoleMember)
	if code, _ := h.call(t, "POST", "/api/v1/account/delete", fresh, spec.AccountDeleteInput{Confirm: "nope"}, nil); code != http.StatusBadRequest {
		t.Fatalf("a wrong confirmation: %d", code)
	}
	h.mustCall(t, "POST", "/api/v1/account/delete", fresh, spec.AccountDeleteInput{Confirm: "mai@example.com"}, nil)
	if code, _ := h.call(t, "GET", "/api/v1/me", fresh, nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("the deleted account's token: %d", code)
	}
}

// slowBody is a request body whose first byte waits: reading says that the
// server is past its checks and reads it, resume lets it.
type slowBody struct {
	io.Reader
	reading, resume chan struct{}
	once            sync.Once
}

func (b *slowBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.reading); <-b.resume })
	return b.Reader.Read(p)
}

// An account suspended while its request to delete itself is on its way stays,
// with what it holds; an admin still deletes it.
func TestASuspensionStopsADeletionOnItsWay(t *testing.T) {
	h := newHarness(t)
	owner, _ := h.Public(t)
	mai, token := h.Member(t, "mai@example.com", account.RoleMember)
	body := &slowBody{Reader: strings.NewReader(`{"confirm":"mai@example.com"}`), reading: make(chan struct{}), resume: make(chan struct{})}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/account/delete", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, done := httptest.NewRecorder(), make(chan struct{})
	go func() { defer close(done); h.API.ServeHTTP(res, req) }()
	select {
	case <-body.reading:
	case <-done:
		t.Fatalf("refused before the body was read: %d %s", res.Code, res.Body)
	}
	err := h.Accounts.Suspend(t.Context(), owner, mai, account.SuspendInput{Suspended: true})
	close(body.resume)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusForbidden {
		t.Errorf("the deletion on its way: %d %s", res.Code, res.Body)
	}
	if _, err := h.Accounts.Get(t.Context(), mai); err != nil {
		t.Fatalf("the suspended account: %v, want it kept", err)
	}
	if err := h.Accounts.DeleteMember(t.Context(), owner, mai, "mai@example.com"); err != nil {
		t.Fatalf("an admin deletes it: %v", err)
	}
}

// Only admins remove other accounts.
func TestRemoveAccountIsAdminOnly(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	victim, _ := h.Member(t, "vic@example.com", account.RoleMember)
	_, member := h.Member(t, "mo@example.com", account.RoleMember)
	path := "/api/v1/accounts/" + string(victim) + "/remove"
	if code, _ := h.call(t, "POST", path, member, spec.AccountDeleteInput{Confirm: "vic@example.com"}, nil); code != http.StatusForbidden {
		t.Fatalf("a member removing an account: %d", code)
	}
	h.mustCall(t, "POST", path, owner, spec.AccountDeleteInput{Confirm: "vic@example.com"}, nil)
	if code, _ := h.call(t, "POST", path, owner, spec.AccountDeleteInput{Confirm: "vic@example.com"}, nil); code != http.StatusNotFound {
		t.Fatalf("removing it again: %d", code)
	}
}
