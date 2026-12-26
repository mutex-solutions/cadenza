package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

const signupTerms = "2026-12"

// signupHarness is a Public server with an owner, open to sign-up, with
// terms when terms is set and the human check when human is not nil; new
// accounts record the terms, as the server wires them.
func signupHarness(t *testing.T, terms bool, human *fakeHuman) (*harness, *testkit.Env, *legal.Service, *http.Client) {
	t.Helper()
	e := testkit.New(t)
	e.Public(t)
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, OpenSignup: true, Local: func() bool { return !e.Accounts.Public() }})
	version := ""
	if terms {
		version = signupTerms
	}
	svc, err := legal.NewService(context.Background(), legal.Deps{Store: e.Store.Legal(), Clock: e.Clock,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"cadenza.test"}, TermsVersion: version})
	must(t, err)
	sg.OnSignUp(func(ctx context.Context, id kernel.OwnerID) error { return svc.RecordTerms(ctx, string(id)) })
	h := harnessFor(t, e, func(d *httpapi.Deps) {
		d.Signin, d.Legal = sg, svc
		d.LegalLinks = spec.Legal{TermsURL: "https://example.com/terms", TermsVersion: version}
		if human != nil {
			d.Human = human
		}
	})
	jar, _ := cookiejar.New(nil)
	return h, e, svc, &http.Client{Jar: jar}
}

// The version says whether sign-up is open; invite-only is the default.
func TestVersionSaysTheSignupMode(t *testing.T) {
	h, _, _, _ := signupHarness(t, false, nil)
	var v spec.Version
	if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || v.Signup != spec.SignupOpen {
		t.Fatalf("open server's version: %d %+v", code, v)
	}
	plain := harnessFor(t, testkit.New(t), nil)
	if code, _ := plain.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || v.Signup != spec.SignupInvite {
		t.Fatalf("default version: %d %+v", code, v)
	}
}

// On an open server with terms, every code request needs them accepted,
// whether or not the address has an account and from the phone too; the
// new account's first sign-in records them, and it is an ordinary member.
func TestOpenSignupNeedsTheTerms(t *testing.T) {
	h, e, svc, browser := signupHarness(t, true, nil)
	e.Member(t, "mai@acme.dev", account.RoleMember)
	before := len(h.SigninMail.Sent()) // The fixture signed in the existing member.
	email := h.srv.URL + "/api/v1/auth/email"
	for _, addr := range []string{"mai@acme.dev", "new@acme.dev"} {
		for _, accepted := range []string{"", "2026-01"} {
			postWant(t, addr+" accepting "+accepted, http.StatusBadRequest, browser, email, spec.EmailLinkInput{Email: addr, AcceptTerms: accepted})
		}
		postWant(t, addr+" from the phone", http.StatusBadRequest, browser, email, spec.EmailLinkInput{Email: addr, AppKey: testAppKey})
	}
	if len(h.SigninMail.Sent()) != before {
		t.Fatal("an email went out without the terms")
	}
	code, body := emailCode(t, h, browser, "new@acme.dev", signupTerms)
	wantCode(t, "the sign-up", http.StatusOK, code, body)
	var out spec.SigninOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Token == "" || !out.NeedsPasskey {
		t.Fatalf("sign-up: %s", body)
	}
	var me spec.Me
	if code, _ := h.call(t, "GET", "/api/v1/me", out.Token, nil, &me); code != http.StatusOK || me.Email != "new@acme.dev" || me.Role != spec.RoleMember {
		t.Fatalf("me: %d %+v", code, me)
	}
	a, err := e.Accounts.ByEmail(ctx, "new@acme.dev")
	must(t, err)
	if got, _, _ := svc.AcceptedTerms(ctx, string(a.ID)); got != signupTerms {
		t.Fatalf("accepted terms = %q", got)
	}
	other, _ := cookiejar.New(nil)
	code, body = emailCode(t, h, &http.Client{Jar: other}, "mai@acme.dev", signupTerms)
	wantCode(t, "an existing member", http.StatusOK, code, body)
}

// A new address's code request needs the human check like any other, and
// the limits answer the same for a new address and an existing one (each
// on a fresh server, so one run's per-IP count doesn't reach the other).
func TestOpenSignupKeepsTheChecksAndLimits(t *testing.T) {
	statuses := func(addr string) []int {
		h, e, _, browser := signupHarness(t, false, &fakeHuman{})
		e.Member(t, "mai@acme.dev", account.RoleMember)
		email := h.srv.URL + "/api/v1/auth/email"
		postWant(t, addr+" without the check", http.StatusForbidden, browser, email, spec.EmailLinkInput{Email: addr})
		var out []int
		for range 8 {
			code, _ := post(t, browser, email, spec.EmailLinkInput{Email: addr, Turnstile: "person"})
			out = append(out, code)
		}
		return out
	}
	known, unknown := statuses("mai@acme.dev"), statuses("new@acme.dev")
	limited := false
	for i := range known {
		if known[i] != unknown[i] {
			t.Fatalf("answers differ: %v / %v", known, unknown)
		}
		limited = limited || known[i] == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatalf("no limit in %v", known)
	}
}
