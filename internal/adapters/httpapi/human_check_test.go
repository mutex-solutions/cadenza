package httpapi_test

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// fakeHuman passes the token "person" for any action and records the
// actions it was asked about.
type fakeHuman struct{ actions []string }

func (f *fakeHuman) SiteKey() string { return "site-key" }

func (f *fakeHuman) Check(_ context.Context, token, _, action string) error {
	f.actions = append(f.actions, action)
	if token != "person" {
		return kernel.Forbidden("this form has to verify you're human")
	}
	return nil
}

// humanHarness is a Public mode server whose owner verified codeOwner, with
// the human check on, and a browser.
func humanHarness(t *testing.T) (*harness, *http.Client, *fakeHuman) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Public(t)
	a := e.Store.Access()
	must(t, a.SetPendingAccountEmail(ctx, owner, codeOwner))
	if _, err := a.VerifyAccountEmail(ctx, owner, codeOwner); err != nil {
		t.Fatal(err)
	}
	human := &fakeHuman{}
	h := harnessFor(t, e, func(d *httpapi.Deps) { d.Human = human })
	jar, _ := cookiejar.New(nil)
	return h, &http.Client{Jar: jar}, human
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// With the check on, the version says so; the web app's code request and
// report need a token, and the phone app's code request does not.
func TestHumanCheckGuardsThePublicForms(t *testing.T) {
	h, browser, human := humanHarness(t)
	var v spec.Version
	if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || v.TurnstileSiteKey != "site-key" {
		t.Fatalf("version: %d %+v", code, v)
	}
	email := h.srv.URL + "/api/v1/auth/email"
	postWant(t, "a code request without the check", http.StatusForbidden, browser, email, spec.EmailLinkInput{Email: codeOwner})
	postWant(t, "a code request with it", http.StatusOK, browser, email, spec.EmailLinkInput{Email: codeOwner, Turnstile: "person"})
	postWant(t, "the app's code request", http.StatusOK, browser, email, spec.EmailLinkInput{Email: codeOwner, AppKey: testAppKey})
	report := h.srv.URL + "/api/v1/reports"
	postWant(t, "a report without the check", http.StatusForbidden, browser, report, spec.ReportInput{URL: h.srv.URL + "/p/x"})
	if len(human.actions) != 3 || human.actions[0] != "email" || human.actions[2] != "report" {
		t.Fatalf("checked %v", human.actions)
	}
}

// The counter-notice form needs the check too. A form opened before the
// server had it sends no such field and still works.
func TestHumanCheckGuardsTheCounterNotice(t *testing.T) {
	h, browser, human := humanHarness(t)
	counter := h.srv.URL + "/api/v1/reports/" + kernel.NewID("rp") + "/counter"
	token := func(s string) spec.CounterInput { return spec.CounterInput{Turnstile: &s} }
	postWant(t, "a new form without the check", http.StatusForbidden, browser, counter, token(""))
	postWant(t, "a new form with a wrong one", http.StatusForbidden, browser, counter, token("script"))
	postWant(t, "a new form with it", http.StatusNotFound, browser, counter, token("person"))
	postWant(t, "a form from before the check", http.StatusNotFound, browser, counter, spec.CounterInput{})
	if len(human.actions) != 3 || human.actions[2] != "counter" {
		t.Fatalf("checked %v", human.actions)
	}
}

// Without the check, or in Local mode, nothing is guarded and the version
// names no site key.
func TestHumanCheckOffChecksNothing(t *testing.T) {
	for name, set := range map[string]func(*httpapi.Deps){
		"off":   func(*httpapi.Deps) {},
		"local": func(d *httpapi.Deps) { d.Human = &fakeHuman{} },
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			h := harnessFor(t, e, set)
			var v spec.Version
			if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || v.TurnstileSiteKey != "" {
				t.Fatalf("version: %d %+v", code, v)
			}
			jar, _ := cookiejar.New(nil)
			code, body := post(t, &http.Client{Jar: jar}, h.srv.URL+"/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner})
			if code == http.StatusForbidden {
				t.Fatalf("a code request was refused with the check off: %s", body)
			}
		})
	}
}

// Setup by email needs the check too, while there is no owner.
func TestHumanCheckGuardsSetup(t *testing.T) {
	e := testkit.New(t)
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: e.BaseURL, OwnerEmail: setupOwner, Local: func() bool { return true }})
	human := &fakeHuman{}
	h := harnessFor(t, e, func(d *httpapi.Deps) { d.Signin, d.Human, d.Accounts = sg, human, nil })
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	url := h.srv.URL + "/api/v1/auth/setup/email"
	postWant(t, "setup without the check", http.StatusForbidden, browser, url, spec.SetupEmailInput{Email: setupOwner})
	postWant(t, "setup with it", http.StatusOK, browser, url, spec.SetupEmailInput{Email: setupOwner, Turnstile: "person"})
	if len(human.actions) != 2 || human.actions[1] != "setup" {
		t.Fatalf("checked %v", human.actions)
	}
}
