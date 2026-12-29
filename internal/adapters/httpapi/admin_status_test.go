package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

type fakeChecks struct{ storage, mail error }

func (f fakeChecks) Storage(context.Context) error { return f.storage }
func (f fakeChecks) Mail() error                   { return f.mail }

// Disabling a member ends its browsers, machines and agent sessions at
// once, for good: enabling it again doesn't bring them back. Its content
// stays, the list says disabled, and nobody disables the owner.
func TestDisablingAnAccountEndsItsSignInsAndKeys(t *testing.T) {
	e := testkit.New(t)
	owner, ownerTok := e.Public(t)
	h := harnessFor(t, e, nil)
	e.Accounts.OnDisable(usecase.OnDisable(e.Signin, e.Access, e.Sharing))
	id, tok := e.Member(t, "mai@acme.dev", account.RoleMember)
	start, err := e.Access.PairStart(ctx, "laptop", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	must(t, err)
	_, err = e.Access.PairApprove(ctx, id, start.Code, "laptop")
	must(t, err)
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	must(t, err)
	sessionKey, _ := e.Session(t, poll.MachineKey, "s1")

	if a := accountOf(t, h, ownerTok, id); a.Status != spec.AccountActive || a.LastActiveAt == 0 || a.Usage.Machines != 1 {
		t.Fatalf("member before: %+v", a)
	}
	path := "/api/v1/accounts/" + string(id) + "/suspend"
	if code, body := h.call(t, "POST", path, ownerTok, spec.AccountSuspendInput{Suspended: true}, nil); code != http.StatusOK {
		t.Fatalf("disable: %d %+v", code, body)
	}
	if code, body := h.call(t, "POST", path, ownerTok, spec.AccountSuspendInput{Suspended: false}, nil); code != http.StatusOK {
		t.Fatalf("enable: %d %+v", code, body)
	}
	checkKeysEnded(t, e, map[string]string{"browser": tok, "machine": poll.MachineKey, "agent session": sessionKey})
	if _, err := e.SignIn(id); err != nil {
		t.Fatalf("a new sign-in after enabling: %v", err)
	}
	if code, _ := h.call(t, "POST", path, ownerTok, spec.AccountSuspendInput{Suspended: true}, nil); code != http.StatusOK {
		t.Fatal("disable again")
	}
	if a := accountOf(t, h, ownerTok, id); a.Status != spec.AccountDisabled || !a.Suspended {
		t.Fatalf("member after: %+v", a)
	}
	admin, adminTok := e.Member(t, "ana@acme.dev", account.RoleAdmin)
	if code, _ := h.call(t, "POST", "/api/v1/accounts/"+string(owner)+"/suspend", adminTok, spec.AccountSuspendInput{Suspended: true}, nil); code != http.StatusForbidden {
		t.Fatalf("an admin disabled the owner: %d", code)
	}
	if code, _ := h.call(t, "POST", "/api/v1/accounts/"+string(admin)+"/suspend", adminTok, spec.AccountSuspendInput{Suspended: true}, nil); code != http.StatusForbidden {
		t.Fatalf("an admin disabled themselves: %d", code)
	}
}

// admin-status says what is set up and working, for admins only.
func TestAdminStatus(t *testing.T) {
	e := testkit.New(t)
	_, ownerTok := e.Public(t)
	h := harnessFor(t, e, func(d *httpapi.Deps) {
		d.StorageKind, d.PushApps, d.WebSources = "S3", true, func(bool) bool { return true }
	})
	_, memberTok := e.Member(t, "mai@acme.dev", account.RoleMember)
	if code, _ := h.call(t, "GET", "/api/v1/admin/status", memberTok, nil, nil); code != http.StatusForbidden {
		t.Fatalf("a member read the status: %d", code)
	}
	var st spec.ServerStatus
	if code, _ := h.call(t, "GET", "/api/v1/admin/status", ownerTok, nil, &st); code != http.StatusOK {
		t.Fatalf("status: %d", code)
	}
	checkStatus(t, st)
	h.API.SetChecks(fakeChecks{storage: errors.New("bucket gone"), mail: errors.New("no TLS")})
	if code, _ := h.call(t, "GET", "/api/v1/admin/status", ownerTok, nil, &st); code != http.StatusOK || st.Storage.OK || st.Email.OK {
		t.Fatalf("failing status: %d %+v", code, st)
	}
}

// The version tells the apps the sign-in methods, the server's own link
// hosts and which notifications it sends; never anything private.
func TestVersionCapabilities(t *testing.T) {
	e := testkit.New(t)
	h := harnessFor(t, e, func(d *httpapi.Deps) { d.ShareHosts = []string{"cadenza.example.com"} })
	var v spec.Version
	if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK {
		t.Fatalf("version: %d", code)
	}
	if len(v.ShareHosts) != 1 || v.ShareHosts[0] != "cadenza.example.com" || !v.Push.Web || v.Push.Apps || v.SigninMethods == nil {
		t.Fatalf("version: %+v", v)
	}
}

// accountOf is one account as GET /api/v1/accounts lists it.
func accountOf(t *testing.T, h *harness, tok string, id kernel.OwnerID) spec.Account {
	t.Helper()
	var list spec.AccountList
	if code, _ := h.call(t, "GET", "/api/v1/accounts", tok, nil, &list); code != http.StatusOK {
		t.Fatalf("accounts: %d", code)
	}
	for _, a := range list.Accounts {
		if a.ID == string(id) {
			return a
		}
	}
	t.Fatalf("account %s not listed", id)
	return spec.Account{}
}

// checkKeysEnded fails when any of the keys still signs in.
func checkKeysEnded(t *testing.T, e *testkit.Env, keys map[string]string) {
	t.Helper()
	for name, key := range keys {
		if _, err := e.Access.Authenticate(ctx, key); err == nil {
			t.Fatalf("the %s still works after the account was disabled", name)
		}
	}
}

// checkStatus checks the admin status of a Public server with S3, app push and web sources.
func checkStatus(t *testing.T, st spec.ServerStatus) {
	t.Helper()
	if st.Mode != spec.ModePublic || st.Signup != spec.SignupInvite || !st.WebSources || st.Version != "test" ||
		!st.Storage.OK || st.Storage.Detail != "S3" || st.Push.Detail != "browsers and phone apps" ||
		!st.Email.Configured || !st.Email.OK || st.Turnstile.Configured {
		t.Fatalf("status: %+v", st)
	}
}
