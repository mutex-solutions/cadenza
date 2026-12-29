package httpapi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const linksPath = "/api/v1/invite-links"

func inviteHarnessWithPasskeys(t *testing.T) *harness {
	t.Helper()
	e := testkit.New(t)
	pk, err := webauthn.New(webauthn.Config{RPID: "cadenza.test", RPName: "Cadenza", Origins: []string{e.BaseURL}})
	must(t, err)
	return harnessFor(t, e, func(d *httpapi.Deps) {
		d.Signin = access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus,
			BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, Passkeys: pk})
	})
}

func TestInviteLinks(t *testing.T) {
	h := inviteHarnessWithPasskeys(t)
	_, owner := h.Public(t)
	h.Mail.Off = true
	_, admin := h.Member(t, "admin@example.org", spec.RoleAdmin)
	makeLink := func(body any) (string, string) {
		t.Helper()
		var out struct{ ID, Link string }
		h.mustCall(t, "POST", linksPath, admin, body, &out)
		token := strings.TrimPrefix(out.Link, h.BaseURL+"/signin/email#token=")
		if !strings.HasPrefix(token, "cz_join_") || out.ID == "" {
			t.Fatal("missing link or ID")
		}
		return out.ID, token
	}
	join := func(token, name string, want int) {
		t.Helper()
		var signed spec.SigninOutput
		code, e := h.call(t, "POST", linksPath+"/join", "", map[string]string{"token": token, "name": name, "role": "owner", "email": "admin@example.org"}, &signed)
		if code != want || code == 200 && !signed.NeedsPasskey {
			t.Fatalf("join: %d %+v, want %d and passkey prompt on success", code, e, want)
		}
	}
	check := func(token string, want int) {
		t.Helper()
		var out map[string]any
		code, e := h.call(t, "POST", linksPath+"/check", "", spec.InviteTokenInput{Token: token}, &out)
		if code != want || len(out) != 0 || code == 404 && e.Message != "this invite link is no longer valid" {
			t.Fatalf("check: %d %+v %+v, want %d", code, out, e, want)
		}
	}
	_, token := makeLink(map[string]string{"role": "admin"})
	check(token, 200)
	join(token, "Ada", 200)
	check(token, 404)
	check("cz_join_missing", 404)
	join(token, "Another", 404)
	id, group := makeLink(map[string]int{"people": 3, "days": 30})
	join(group, "Bo", 200)
	join(group, "Cam", 200)
	h.mustCall(t, "DELETE", linksPath+"/"+id, owner, nil, nil)
	check(group, 404)
	join(group, "Dee", 404)
	checkLinkHistory(t, h, owner, id)
	checkLinkMembers(t, h)
	for _, body := range []map[string]int{{"people": 17}, {"days": 2}, {"people": -1}} {
		if code, _ := h.call(t, "POST", linksPath, admin, body, nil); code < 400 {
			t.Fatal("accepted invalid or over-budget link")
		}
	}
	_, short := makeLink(map[string]int{"days": 1})
	h.Clock.Advance(24 * time.Hour)
	check(short, 404)
	join(short, "Late", 404)
}

func TestInviteLinkTryLimit(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = kernel.NewFakeClock(time.Unix(1000, 0)) })
	h.Public(t)
	for i := 0; i <= 10; i++ {
		code, _ := h.call(t, "POST", linksPath+"/check", "", spec.InviteTokenInput{Token: "invalid"}, nil)
		if i < 10 && code != 404 || i == 10 && code != 429 {
			t.Fatalf("check %d: %d", i+1, code)
		}
	}
	for i := 0; i <= 20; i++ {
		code, _ := h.call(t, "POST", linksPath+"/join", "", map[string]string{"name": "Ada", "token": "invalid"}, nil)
		if i < 10 && code != 404 || i >= 10 && code != 429 {
			t.Fatalf("join %d: %d", i+1, code)
		}
	}
}

func TestInviteLinksOffInLocalMode(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	if code, _ := h.call(t, "POST", linksPath, owner, struct{}{}, nil); code != 409 {
		t.Fatalf("Local create: %d, want 409", code)
	}
	if code, _ := h.call(t, "POST", linksPath+"/join", "", map[string]string{"name": "Ada", "token": "x"}, nil); code != 409 {
		t.Fatalf("Local join: %d, want 409", code)
	}
}

func TestInviteLinkRequiresTheServersChecks(t *testing.T) {
	human := &fakeHuman{}
	h, e, legal, _ := signupHarness(t, true, human)
	_, admin := e.Member(t, "a@example.com", spec.RoleAdmin)
	var out struct{ Link string }
	h.mustCall(t, "POST", linksPath, admin, struct{}{}, &out)
	body := map[string]string{"token": strings.TrimPrefix(out.Link, e.BaseURL+"/signin/email#token="), "name": "Ari"}
	join := func(want int) {
		t.Helper()
		var signed spec.SigninOutput
		code, _ := h.call(t, "POST", linksPath+"/join", "", body, &signed)
		if code != want {
			t.Fatalf("join: %d, want %d", code, want)
		}
		if code == 200 {
			var me spec.Me
			h.mustCall(t, "GET", "/api/v1/me", signed.Token, nil, &me)
			version, _, err := legal.AcceptedTerms(t.Context(), me.OwnerID)
			if err != nil || version != signupTerms || me.Role != "member" {
				t.Fatal("member or terms missing")
			}
		}
	}
	join(403)
	body["turnstile"] = "person"
	join(400)
	body["accept_terms"] = signupTerms
	join(200)
	if human.actions[0] != "invite" {
		t.Fatal("wrong human check")
	}
}

func TestInviteLinkRespectsChangedSignInPolicy(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	var out struct{ Link string }
	h.mustCall(t, "POST", linksPath, owner, struct{}{}, &out)
	must(t, h.Store.Access().SaveSigninSettings(t.Context(), []byte(`{"sso":{"on":true,"only":true}}`), h.Clock.Now()))
	if code, _ := h.call(t, "POST", linksPath+"/join", "", map[string]string{"name": "Ada", "token": strings.TrimPrefix(out.Link, h.BaseURL+"/signin/email#token=")}, nil); code != 403 {
		t.Fatalf("SSO only: %d, want 403", code)
	}
}

func checkLinkHistory(t *testing.T, h *harness, owner, id string) {
	t.Helper()
	var list struct {
		Links []struct {
			ID, Link     string
			People, Used int
			Joined       []string
			Ended        bool
			Expires      int64 `json:"expires_at"`
		}
	}
	h.mustCall(t, "GET", "/api/v1/invites", owner, nil, &list)
	if len(list.Links) != 2 {
		t.Fatal("missing invite history")
	}
	for _, l := range list.Links {
		if l.Link != "" || !l.Ended {
			t.Fatal("ended link still exposed")
		}
		if l.ID == id {
			if l.People != 3 || l.Used != 2 || strings.Join(l.Joined, ",") != "Bo,Cam" {
				t.Fatal("wrong group history")
			}
		} else if l.People != 1 || l.Expires != h.Clock.Now().Add(7*24*time.Hour).UnixMilli() {
			t.Fatal("wrong defaults")
		}
	}
}

func checkLinkMembers(t *testing.T, h *harness) {
	t.Helper()
	accounts, err := h.Accounts.Accounts(t.Context(), accessdomain.SingletonOwnerID)
	if err != nil {
		t.Fatal(err)
	}
	if h.Accounts.Invited() != 3 {
		t.Fatal("joined members not counted")
	}
	if len(accounts.Accounts) != 5 {
		t.Fatalf("got %d accounts", len(accounts.Accounts))
	}
	members := 0
	for _, a := range accounts.Accounts {
		if a.Name == "Ada" || a.Name == "Bo" || a.Name == "Cam" {
			members++
			if a.Role != "member" || a.Email != "" {
				t.Fatal("link assigned privileges or email")
			}
		}
	}
	if members != 3 {
		t.Fatal("missing members")
	}
}

// A home server with no domain has neither passkeys nor necessarily email.
func TestInviteLinkWithoutPasskeys(t *testing.T) {
	checkLinkRecovery(t, newHarness(t), false)
}

func TestInviteLinkPostponePasskey(t *testing.T) {
	checkLinkRecovery(t, inviteHarnessWithPasskeys(t), true)
}

func checkLinkRecovery(t *testing.T, h *harness, passkeys bool) {
	t.Helper()
	_, owner := h.Public(t)
	h.Mail.Off = true
	var out struct{ Link string }
	h.mustCall(t, "POST", linksPath, owner, struct{}{}, &out)
	var joined spec.InviteJoinOutput
	h.mustCall(t, "POST", linksPath+"/join", "", map[string]string{"name": "Bo", "token": strings.TrimPrefix(out.Link, h.BaseURL+"/signin/email#token=")}, &joined)
	if joined.NeedsPasskey != passkeys {
		t.Fatalf("passkey prompt = %t, want %t", joined.NeedsPasskey, passkeys)
	}
	h.Clock.Advance(11 * time.Minute)
	if passkeys {
		for _, path := range []string{"passkeys/start", "recovery-codes"} {
			if code, _ := h.call(t, "POST", "/api/v1/auth/"+path, joined.Token, struct{}{}, nil); code != 403 {
				t.Fatalf("%s after 11 minutes: got %d, want 403", path, code)
			}
		}
	}
	if len(joined.RecoveryCodes) == 0 {
		t.Fatal("no recovery codes at join; cannot sign back in after 11 minutes")
	}
	var before, after spec.Me
	h.mustCall(t, "GET", "/api/v1/me", joined.Token, nil, &before)
	var signed spec.SigninOutput
	h.mustCall(t, "POST", "/api/v1/auth/recovery", "", spec.RecoveryInput{Code: joined.RecoveryCodes[0]}, &signed)
	h.mustCall(t, "GET", "/api/v1/me", signed.Token, nil, &after)
	if before.OwnerID == "" || before.OwnerID != after.OwnerID || after.Role != "member" {
		t.Fatal("recovery did not reopen the same member account")
	}
}
