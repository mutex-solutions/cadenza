package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

var testNow = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

func setup(t *testing.T) (*fakeProvider, *SSO, access.SSOConfig) {
	t.Helper()
	f := newFakeProvider(t)
	s := New(Options{AllowHTTP: true, AllowLoopback: true, Now: func() time.Time { return testNow }})
	return f, s, access.SSOConfig{Issuer: f.issuer(), ClientID: "cadenza", ClientSecret: "test-secret"}
}

func exchange(t *testing.T, s *SSO, c access.SSOConfig) (*access.SSOClaims, error) {
	t.Helper()
	return s.Exchange(context.Background(), c, "code-1", "verifier-1", "https://cadenza.example.com/auth/sso/callback")
}

func TestAuthURL(t *testing.T) {
	f, s, c := setup(t)
	raw, err := s.AuthURL(context.Background(), c, access.SSORequest{State: "st", Nonce: "nn", CodeChallenge: "ch",
		RedirectURI: "https://cadenza.example.com/auth/sso/callback"})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	want := map[string]string{"response_type": "code", "client_id": "cadenza", "state": "st", "nonce": "nn",
		"code_challenge": "ch", "code_challenge_method": "S256", "scope": "openid email profile",
		"redirect_uri": "https://cadenza.example.com/auth/sso/callback"}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if u.Scheme+"://"+u.Host+u.Path != f.issuer()+"/auth" {
		t.Errorf("auth endpoint %s", raw)
	}
	if _, err := s.AuthURL(context.Background(), c, access.SSORequest{State: "st", Nonce: "nn"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("no PKCE challenge: %v", err)
	}
}

func TestPlainHTTPIssuerRefused(t *testing.T) {
	f := newFakeProvider(t)
	s := New(Options{})
	_, err := s.AuthURL(context.Background(), access.SSOConfig{Issuer: f.issuer(), ClientID: "cadenza"},
		access.SSORequest{State: "s", Nonce: "n", CodeChallenge: "c"})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("http issuer: %v", err)
	}
}

func TestExchangeGoodToken(t *testing.T) {
	f, s, c := setup(t)
	f.next(f.sign("k1", f.claims(testNow), nil))
	cl, err := exchange(t, s, c)
	if err != nil {
		t.Fatal(err)
	}
	if cl.Issuer != f.issuer() || cl.Subject != "user-1" || cl.Nonce != "n-1" || cl.Email != "alice@acme.dev" ||
		!cl.EmailVerified || cl.Name != "Alice" || !cl.Expiry.Equal(testNow.Add(5*time.Minute).Truncate(time.Second)) {
		t.Errorf("claims %+v", cl)
	}
	if !slices.Equal(cl.Groups, []string{"cadenza-admins", "staff"}) {
		t.Errorf("groups %v", cl.Groups)
	}
	form := f.lastForm
	if form.Get("code_verifier") != "verifier-1" || form.Get("code") != "code-1" || form.Get("grant_type") != "authorization_code" {
		t.Errorf("token request %v", form)
	}
}

func TestExchangeRejectsBadTokens(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		change func(map[string]any)
		signer *rsa.PrivateKey
	}{
		{"wrong audience", func(m map[string]any) { m["aud"] = "someone-else" }, nil},
		{"expired", func(m map[string]any) { m["exp"] = testNow.Add(-time.Minute).Unix() }, nil},
		{"wrong issuer", func(m map[string]any) { m["iss"] = "https://evil.example.com" }, nil},
		{"bad signature", func(map[string]any) {}, other},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, s, c := setup(t)
			m := f.claims(testNow)
			tc.change(m)
			f.next(f.sign("k1", m, tc.signer))
			// The code is what the browser comes back with: the web app has its words.
			if _, err := exchange(t, s, c); !kernel.Is(err, kernel.KindUnauthorized) || !kernel.HasReason(err, kernel.ReasonSSOFailed) {
				t.Fatalf("got %v, want unauthorized with the code %s", err, kernel.ReasonSSOFailed)
			}
		})
	}
}

func TestExchangeFollowsKeyRotation(t *testing.T) {
	f, s, c := setup(t)
	f.next(f.sign("k1", f.claims(testNow), nil))
	if _, err := exchange(t, s, c); err != nil {
		t.Fatal(err)
	}
	// The provider rotates: k2 is new, k1 is withdrawn.
	f.addKey("k2")
	f.next(f.sign("k2", f.claims(testNow), nil))
	if _, err := exchange(t, s, c); err != nil {
		t.Fatalf("token from the new key: %v", err)
	}
	old := f.sign("k1", f.claims(testNow), nil)
	f.removeKey("k1")
	// A fresh adapter has no cached k1: a token signed by a withdrawn key fails.
	s2 := New(Options{AllowHTTP: true, AllowLoopback: true, Now: func() time.Time { return testNow }})
	f.next(old)
	if _, err := exchange(t, s2, c); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("token from a withdrawn key: %v", err)
	}
}

func TestDiscoveryIsCached(t *testing.T) {
	now := testNow
	f := newFakeProvider(t)
	s := New(Options{AllowHTTP: true, AllowLoopback: true, DiscoveryTTL: time.Minute, Now: func() time.Time { return now }})
	c := access.SSOConfig{Issuer: f.issuer(), ClientID: "cadenza"}
	p1, err := s.provider(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.provider(context.Background(), c)
	if err != nil || p1 != p2 {
		t.Fatalf("second lookup should be cached: %v", err)
	}
	now = now.Add(2 * time.Minute)
	if p3, err := s.provider(context.Background(), c); err != nil || p3 == p1 {
		t.Fatalf("stale entry should be refetched: %v", err)
	}
}

func TestUnreachableProvider(t *testing.T) {
	s := New(Options{AllowHTTP: true})
	_, err := s.AuthURL(context.Background(), access.SSOConfig{Issuer: "http://127.0.0.1:1", ClientID: "c"},
		access.SSORequest{State: "s", Nonce: "n", CodeChallenge: "c"})
	if !kernel.Is(err, kernel.KindUnavailable) || !kernel.HasReason(err, kernel.ReasonSSOAway) {
		t.Fatalf("got %v, want unavailable with the code %s", err, kernel.ReasonSSOAway)
	}
}

func TestGroupNamesAndEmailVerified(t *testing.T) {
	if got := groupNames([]string{"/a", "b", " ", "/"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("groups %v", got)
	}
	for in, want := range map[string]bool{`true`: true, `"true"`: true, `"FALSE"`: false, `1`: false, `false`: false} {
		var b flexibleBool
		if err := b.UnmarshalJSON([]byte(in)); err != nil || bool(b) != want {
			t.Errorf("%s: %v %v", in, b, err)
		}
	}
}
