package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// serverWide are the calls that change or read the whole server rather than
// the caller's own account. Each must be an admin call: a member reaching one
// could take the server over (pointing SSO at their own issuer) or see other
// people's data (reports, pending devices).
var serverWide = []string{
	"signin-settings", "signin-settings-set", "signin-settings-change", // the server's sign-in methods and company SSO
	"reports", "report-view", "report-decide", // legal reports against anyone's shared copies
	"trusted-device-requests", // the server's device queue, with codes
	"discover-pending",        // the server's pairing queue, with codes
	"server-mode-set", "accounts", "account-role", "account-suspend", "account-remove", "account-quota", "account-handle-remove",
	"invite-link-create", "invite-link-end", "invites", "invite-create", "invite-revoke",
	"account-reports", "account-report", "account-report-resolve", "admin-log", "admin-status",
	"update-check", "update-check-set",
}

func TestServerWideCallsAreAdminOnly(t *testing.T) {
	admin := map[string]bool{}
	for _, e := range spec.Endpoints {
		if e.Guard == spec.GuardAdmin {
			admin[e.Name] = true
		}
	}
	for _, name := range serverWide {
		if !admin[name] {
			t.Errorf("%s changes or reads the whole server: its guard must be %q", name, spec.GuardAdmin)
		}
	}
}

// TestMemberIsRefusedEveryAdminCall signs in a member and calls every admin
// endpoint: each must answer the same 403 (so a member can't tell them
// apart) and change nothing.
func TestMemberIsRefusedEveryAdminCall(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, member := h.Member(t, "m@example.com", spec.RoleMember)
	n := 0
	for _, e := range spec.Endpoints {
		if e.Guard != spec.GuardAdmin {
			continue
		}
		n++
		path := strings.NewReplacer("{id}", "x", "{name}", "x", "{sha256}", "x").Replace(e.Path)
		var body any
		if e.Input != nil {
			body = map[string]any{}
		}
		code, got := h.call(t, e.Method, path, member, body, nil)
		if code != http.StatusForbidden {
			t.Errorf("%s as a member: %d %+v, want 403", e.Name, code, got)
		}
	}
	if n < len(serverWide) {
		t.Errorf("only %d admin endpoints, want at least %d", n, len(serverWide))
	}
}

// TestAdminAreaAnswersMembersAlike: a path under /api/v1/admin/ that is no call
// answers a member 403 like the real ones, and an admin 404.
func TestAdminAreaAnswersMembersAlike(t *testing.T) {
	h := newHarness(t)
	_, ownerToken := h.Public(t)
	_, member := h.Member(t, "m@example.com", spec.RoleMember)
	for _, path := range []string{"/api/v1/admin/users", "/api/v1/admin/log", "/api/v1/admin/nothing/here"} {
		if code, got := h.call(t, "GET", path, member, nil, nil); code != http.StatusForbidden {
			t.Errorf("member GET %s: %d %+v, want 403", path, code, got)
		}
	}
	if code, _ := h.call(t, "GET", "/api/v1/admin/users", ownerToken, nil, nil); code != http.StatusNotFound {
		t.Errorf("owner GET /api/v1/admin/users: %d, want 404", code)
	}
	if code, _ := h.call(t, "GET", "/api/v1/admin/users", "", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("signed out GET /api/v1/admin/users: %d, want 401", code)
	}
}

// TestMemberCannotRepointSSO is the take-over the admin guard stops: a member
// pointing company SSO at an issuer they run.
func TestMemberCannotRepointSSO(t *testing.T) {
	h := newHarness(t)
	_, ownerToken := h.Public(t)
	_, member := h.Member(t, "m@example.com", spec.RoleMember)
	in := spec.SigninSettings{Passkey: true, SSO: &spec.SSOSettings{On: true, Name: "Evil", Issuer: "https://evil.example",
		ClientID: "c", ClientSecret: "s"}}
	if code, _ := h.call(t, "POST", "/api/v1/auth/settings", member, in, nil); code != http.StatusForbidden {
		t.Fatalf("member set SSO: %d, want 403", code)
	}
	var now spec.SigninSettings
	h.mustCall(t, "GET", "/api/v1/auth/settings", ownerToken, nil, &now)
	if now.SSO != nil && now.SSO.Issuer == "https://evil.example" {
		t.Fatal("the member's SSO issuer was saved")
	}
}

// TestAdminReachesAdminCalls keeps the guard from locking out the people it
// is for: the owner and an admin both read the sign-in settings.
func TestAdminReachesAdminCalls(t *testing.T) {
	h := newHarness(t)
	_, ownerToken := h.Public(t)
	_, admin := h.Member(t, "a@example.com", spec.RoleAdmin)
	for _, tok := range []string{ownerToken, admin} {
		h.mustCall(t, "GET", "/api/v1/auth/settings", tok, nil, nil)
		h.mustCall(t, "GET", "/api/v1/reports", tok, nil, nil)
	}
}
