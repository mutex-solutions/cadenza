package httpapi_test

import (
	"net/http"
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
