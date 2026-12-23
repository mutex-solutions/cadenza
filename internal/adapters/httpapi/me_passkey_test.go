package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// The web app offers a passkey when me asks for one, so me must say so for an
// owner who just signed in by email.
func TestMeOffersAPasskeyAfterAnEmailedSignIn(t *testing.T) {
	pk, err := webauthn.New(webauthn.Config{RPID: "cadenza.test", RPName: "Cadenza", Origins: []string{"https://cadenza.test"}})
	if err != nil {
		t.Fatal(err)
	}
	h, browser := ownerAddressHarness(t, nil, func(e *testkit.Env, d *httpapi.Deps) {
		d.Signin = access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
			BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, OwnerEmail: setupOwner, Passkeys: pk})
	})
	code, body := emailCode(t, h, browser, setupOwner, "")
	wantCode(t, "the owner's emailed sign-in", http.StatusOK, code, body)
	var out spec.SigninOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	var me spec.Me
	if code, _ := h.call(t, "GET", "/api/v1/me", out.Token, nil, &me); code != http.StatusOK || !me.NeedsPasskey || me.Role != "owner" || me.Email != setupOwner {
		t.Fatalf("me: %d %+v", code, me)
	}
}
