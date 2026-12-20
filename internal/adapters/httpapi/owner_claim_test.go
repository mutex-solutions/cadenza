package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// claimVersion checks what version says about a Public server with an
// owner address: no setup ever, and whether the owner is still unclaimed.
func claimVersion(t *testing.T, h *harness, unclaimed bool) {
	t.Helper()
	var v spec.Version
	if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || v.SetupNeeded || v.SetupByEmail || v.OwnerUnclaimed != unclaimed {
		t.Fatalf("version: %d %+v", code, v)
	}
}

// emailCode asks for a sign-in code for email in browser and signs in with
// the code that arrived, returning the status and body of the sign-in.
func emailCode(t *testing.T, h *harness, browser *http.Client, email, terms string) (int, string) {
	t.Helper()
	code, body := post(t, browser, h.srv.URL+"/api/v1/auth/email", spec.EmailLinkInput{Email: email, AcceptTerms: terms})
	wantCode(t, "asking for a code for "+email, http.StatusOK, code, body)
	var s spec.EmailCodeSent
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	return post(t, browser, h.srv.URL+"/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: s.Attempt, Code: lastCode(t, h.SigninMail)})
}

// A Public server with CADENZA_OWNER_EMAIL needs no setup: it works from the
// start, no setup (token, own computer or email) makes an owner, another
// address gets no email, and the owner address's first emailed sign-in
// makes it the owner, passwordless; later sign-ins are ordinary ones.
func TestOwnerAddressClaimsTheServerAtItsFirstSignIn(t *testing.T) {
	h, browser := ownerAddressHarness(t, nil, nil)
	claimVersion(t, h, true)
	postWant(t, "the setup token", http.StatusForbidden, browser, h.srv.URL+"/api/v1/auth/setup", spec.SetupInput{SetupToken: h.Access.NewSetupToken(), Password: "correct horse battery"})
	code, _ := h.call(t, "POST", "/api/v1/auth/setup", "", spec.SetupInput{Password: "correct horse battery"}, nil)
	wantCode(t, "setup from the server's own computer", http.StatusForbidden, code, "")
	postWant(t, "a setup email", http.StatusForbidden, browser, h.srv.URL+"/api/v1/auth/setup/email", spec.SetupEmailInput{Email: setupOwner})

	code, body := post(t, browser, h.srv.URL+"/api/v1/auth/email", spec.EmailLinkInput{Email: "intruder@example.org"})
	wantCode(t, "another address", http.StatusOK, code, body)
	if len(h.SigninMail.Sent()) != 0 {
		t.Fatal("another address got an email")
	}

	code, body = emailCode(t, h, browser, " Owner@Example.COM ", "")
	wantCode(t, "the owner address's first sign-in", http.StatusOK, code, body)
	var out spec.SigninOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Token == "" || !out.NeedsPasskey {
		t.Fatalf("first sign-in: %s", body)
	}
	var me spec.Me
	if code, _ := h.call(t, "GET", "/api/v1/me", out.Token, nil, &me); code != http.StatusOK || me.Email != setupOwner || me.Role != "owner" {
		t.Fatalf("me: %d %+v", code, me)
	}
	claimVersion(t, h, false)
	passwordlessAfterSetup(t, h, browser, out.Token, http.StatusUnauthorized)

	// Signing in again is an ordinary sign-in to the same owner.
	other, _ := cookiejar.New(nil)
	code, body = emailCode(t, h, &http.Client{Jar: other}, setupOwner, "")
	wantCode(t, "a later sign-in", http.StatusOK, code, body)
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.call(t, "GET", "/api/v1/me", out.Token, nil, &me); code != http.StatusOK || me.Role != "owner" {
		t.Fatalf("me after a later sign-in: %d %+v", code, me)
	}
}

// With terms, every emailed sign-in needs them accepted while the owner is
// unclaimed (the same answer for every address), the phone is sent to the
// browser, and the first sign-in records that the owner accepted them.
func TestOwnerClaimNeedsTheTerms(t *testing.T) {
	var svc *legal.Service
	links := spec.Legal{TermsURL: "https://example.com/terms", TermsVersion: "2026-12"}
	h, browser := ownerAddressHarness(t, nil, func(e *testkit.Env, d *httpapi.Deps) {
		var err error
		svc, err = legal.NewService(context.Background(), legal.Deps{Store: e.Store.Legal(), Clock: e.Clock,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"cadenza.test"}, TermsVersion: "2026-12"})
		if err != nil {
			t.Fatal(err)
		}
		d.Legal, d.LegalLinks = svc, links
	})
	for _, email := range []string{"intruder@example.org", setupOwner} {
		for _, accepted := range []string{"", "2026-01"} {
			code, body := post(t, browser, h.srv.URL+"/api/v1/auth/email", spec.EmailLinkInput{Email: email, AcceptTerms: accepted})
			wantCode(t, email+" accepting "+accepted, http.StatusBadRequest, code, body)
		}
	}
	code, body := post(t, browser, h.srv.URL+"/api/v1/auth/email", spec.EmailLinkInput{Email: setupOwner, AppKey: testAppKey})
	if code != http.StatusBadRequest || !strings.Contains(body, "browser") {
		t.Fatalf("the phone: %d %s", code, body)
	}
	if len(h.SigninMail.Sent()) != 0 {
		t.Fatal("an email went out without the terms")
	}
	code, body = emailCode(t, h, browser, setupOwner, "2026-12")
	wantCode(t, "the first sign-in", http.StatusOK, code, body)
	if got, _, _ := svc.AcceptedTerms(context.Background(), legal.OwnerSubject); got != "2026-12" {
		t.Fatalf("accepted terms = %q", got)
	}
	// Once there is an owner, signing in needs no terms.
	other, _ := cookiejar.New(nil)
	code, body = emailCode(t, h, &http.Client{Jar: other}, setupOwner, "")
	wantCode(t, "a later sign-in", http.StatusOK, code, body)
}
