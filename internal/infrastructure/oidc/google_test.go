package oidc

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const googleIssuer = "https://accounts.google.com"

// toFake sends every request to the fake provider, whatever host it names.
type toFake struct{ base *url.URL }

func (rt toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = rt.base.Scheme, rt.base.Host
	return http.DefaultTransport.RoundTrip(r)
}

// setupGoogle is a fake provider that answers as Google.
func setupGoogle(t *testing.T) (*fakeProvider, *SSO, access.SSOConfig) {
	t.Helper()
	f := newFakeProvider(t)
	f.as = googleIssuer
	base, err := url.Parse(f.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Options{Client: &http.Client{Transport: toFake{base}}, Now: func() time.Time { return testNow }})
	return f, s, access.SSOConfig{Issuer: googleIssuer, ClientID: "cadenza", ClientSecret: "test-secret"}
}

// The hosted domain comes from the checked ID token, with either way Google
// writes its issuer.
func TestGoogleHostedDomainIsRead(t *testing.T) {
	for _, iss := range []string{googleIssuer, "accounts.google.com"} {
		f, s, c := setupGoogle(t)
		m := f.claims(testNow)
		m["iss"], m["hd"] = iss, "acme.dev"
		f.next(f.sign("k1", m, nil))
		cl, err := exchange(t, s, c)
		if err != nil || cl.HostedDomain != "acme.dev" {
			t.Errorf("issuer %s: %+v %v", iss, cl, err)
		}
		delete(m, "hd")
		f.next(f.sign("k1", m, nil))
		if cl, err = exchange(t, s, c); err != nil || cl.HostedDomain != "" {
			t.Errorf("issuer %s, a private account: %+v %v", iss, cl, err)
		}
	}
}

// Another provider may use the name hd for anything: signing in still works.
func TestHostedDomainOfAnotherShapeIsLeftOut(t *testing.T) {
	for _, hd := range []any{7, true, nil, []string{"acme.dev"}, map[string]any{"a": 1}} {
		f, s, c := setup(t)
		m := f.claims(testNow)
		m["hd"] = hd
		f.next(f.sign("k1", m, nil))
		if cl, err := exchange(t, s, c); err != nil || cl.HostedDomain != "" {
			t.Errorf("hd %v: %+v %v", hd, cl, err)
		}
	}
}
