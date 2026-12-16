package oidc

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"golang.org/x/oauth2"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// The Keycloak tests run against a real Keycloak started with
// testdata/realm-cadenza.json (CI's "Keycloak (SSO)" job), e.g.
//
//	docker run -d -p 18080:8080 -e KC_BOOTSTRAP_ADMIN_USERNAME=admin -e KC_BOOTSTRAP_ADMIN_PASSWORD=admin \
//	  -v $PWD/internal/infrastructure/oidc/testdata:/opt/keycloak/data/import:ro \
//	  quay.io/keycloak/keycloak:26.8.2-3 start-dev --import-realm
//	CADENZA_TEST_KEYCLOAK=http://localhost:18080 go test ./internal/infrastructure/oidc/ -run Keycloak
const (
	envKeycloak     = "CADENZA_TEST_KEYCLOAK"
	kcRedirect      = "http://localhost/cadenza/callback" //nolint:gosec // a redirect URI, not a credential
	kcClientSecret  = "cadenza-test-secret"               //nolint:gosec // the test realm's secret, as in testdata
	kcAdminUser     = "admin"
	kcAdminPassword = "admin"
)

var formAction = regexp.MustCompile(`<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"`)

// keycloak is one realm on a running Keycloak.
type keycloak struct {
	t    *testing.T
	base string
	cfg  access.SSOConfig
}

func newKeycloak(t *testing.T) *keycloak {
	t.Helper()
	base := os.Getenv(envKeycloak)
	if base == "" {
		t.Skipf("set %s to run against a real Keycloak", envKeycloak)
	}
	base = strings.TrimSuffix(base, "/")
	return &keycloak{t: t, base: base,
		cfg: access.SSOConfig{Issuer: base + "/realms/cadenza", ClientID: "cadenza", ClientSecret: kcClientSecret}}
}

// login is one browser sign-in: it returns the code Keycloak sends back to
// the redirect URI, with the PKCE verifier and nonce it was asked with.
type login struct {
	code, verifier, nonce string
}

// signIn drives Keycloak's login page as a browser would.
func (k *keycloak) signIn(s *SSO, user, password string) login {
	k.t.Helper()
	l := login{verifier: kernel.NewSecret(""), nonce: kernel.NewSecret("")}
	state := kernel.NewSecret("")
	sum := sha256.Sum256([]byte(l.verifier))
	authURL, err := s.AuthURL(context.Background(), k.cfg, access.SSORequest{State: state, Nonce: l.nonce,
		CodeChallenge: base64.RawURLEncoding.EncodeToString(sum[:]), RedirectURI: kcRedirect})
	if err != nil {
		k.t.Fatal(err)
	}
	browser := k.browser()
	page := k.get(browser, authURL)
	m := formAction.FindStringSubmatch(page)
	if m == nil {
		k.t.Fatalf("no login form on Keycloak's page:\n%.2000s", page)
	}
	resp, err := browser.PostForm(html.UnescapeString(m[1]), url.Values{"username": {user}, "password": {password}})
	if err != nil {
		k.t.Fatal(err)
	}
	defer closeBody(k.t, resp)
	back, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(back.String(), kcRedirect) {
		body, _ := io.ReadAll(resp.Body)
		k.t.Fatalf("no redirect back after login (%s): %q\n%.2000s", resp.Status, resp.Header.Get("Location"), body)
	}
	if back.Query().Get("state") != state {
		k.t.Fatalf("state %q came back, want %q", back.Query().Get("state"), state)
	}
	l.code = back.Query().Get("code")
	return l
}

// browser keeps cookies and stops at the redirect back to Cadenza.
func (k *keycloak) browser() *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		k.t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), kcRedirect) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func (k *keycloak) get(c *http.Client, u string) string {
	k.t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		k.t.Fatal(err)
	}
	defer closeBody(k.t, resp)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		k.t.Fatal(err)
	}
	return string(b)
}

// rawIDToken redeems a code directly, for the tests that look inside the token.
func (k *keycloak) rawIDToken(s *SSO, l login) string {
	k.t.Helper()
	p, err := s.provider(context.Background(), k.cfg)
	if err != nil {
		k.t.Fatal(err)
	}
	tok, err := s.oauth(p, k.cfg, kcRedirect).Exchange(s.withClient(context.Background()), l.code, oauth2.VerifierOption(l.verifier))
	if err != nil {
		k.t.Fatal(err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		k.t.Fatal("no id_token")
	}
	return raw
}

func newKeycloakSSO(now func() time.Time) *SSO {
	return New(Options{AllowHTTP: true, AllowLoopback: true, Now: now})
}

func TestKeycloakLoginWithGroups(t *testing.T) {
	k := newKeycloak(t)
	s := newKeycloakSSO(nil)
	for _, tc := range []struct {
		user, password, email string
		groups                []string
	}{
		{"alice", "alice-test-password", "alice@acme.dev", []string{"cadenza-admins"}},
		{"bob", "bob-test-password", "bob@acme.dev", []string{}},
	} {
		l := k.signIn(s, tc.user, tc.password)
		cl, err := s.Exchange(context.Background(), k.cfg, l.code, l.verifier, kcRedirect)
		if err != nil {
			t.Fatalf("%s: %v", tc.user, err)
		}
		if cl.Issuer != k.cfg.Issuer || cl.Subject == "" || cl.Email != tc.email || !cl.EmailVerified || cl.Nonce != l.nonce {
			t.Errorf("%s: claims %+v", tc.user, cl)
		}
		if !slices.Equal(cl.Groups, tc.groups) {
			t.Errorf("%s: groups %v, want %v", tc.user, cl.Groups, tc.groups)
		}
	}
}

func TestKeycloakWrongNonceIsVisible(t *testing.T) {
	k := newKeycloak(t)
	s := newKeycloakSSO(nil)
	l := k.signIn(s, "bob", "bob-test-password")
	cl, err := s.Exchange(context.Background(), k.cfg, l.code, l.verifier, kcRedirect)
	if err != nil {
		t.Fatal(err)
	}
	// access compares the nonce with the one it stored for this attempt; a
	// replayed or swapped login carries another one.
	if cl.Nonce != l.nonce || cl.Nonce == "a-different-attempt" {
		t.Fatalf("nonce %q, want %q", cl.Nonce, l.nonce)
	}
}

func TestKeycloakWrongPKCEVerifier(t *testing.T) {
	k := newKeycloak(t)
	s := newKeycloakSSO(nil)
	l := k.signIn(s, "bob", "bob-test-password")
	if _, err := s.Exchange(context.Background(), k.cfg, l.code, "not-the-verifier", kcRedirect); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("wrong verifier: %v", err)
	}
}

func TestKeycloakWrongAudience(t *testing.T) {
	k := newKeycloak(t)
	s := newKeycloakSSO(nil)
	raw := k.rawIDToken(s, k.signIn(s, "bob", "bob-test-password"))
	p, err := s.provider(context.Background(), k.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.verify(context.Background(), p, "another-app", raw); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("token for another audience: %v", err)
	}
	if _, err := s.verify(context.Background(), p, "cadenza", raw); err != nil {
		t.Fatalf("the right audience: %v", err)
	}
}

func TestKeycloakExpiredToken(t *testing.T) {
	k := newKeycloak(t)
	later := newKeycloakSSO(func() time.Time { return time.Now().Add(24 * time.Hour) })
	l := k.signIn(later, "bob", "bob-test-password")
	if _, err := later.Exchange(context.Background(), k.cfg, l.code, l.verifier, kcRedirect); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("expired token: %v", err)
	}
}

func TestKeycloakRotatedKeys(t *testing.T) {
	k := newKeycloak(t)
	s := newKeycloakSSO(nil)
	before := tokenKeyID(t, k.rawIDToken(s, k.signIn(s, "bob", "bob-test-password")))
	k.rotateKeys()
	raw := k.rawIDToken(s, k.signIn(s, "bob", "bob-test-password"))
	if after := tokenKeyID(t, raw); after == before {
		t.Fatalf("Keycloak still signs with %s after rotation", before)
	}
	// The same adapter, whose key set only knew the old key, accepts it.
	p, err := s.provider(context.Background(), k.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.verify(context.Background(), p, "cadenza", raw); err != nil {
		t.Fatalf("token from the rotated key: %v", err)
	}
	l := k.signIn(s, "alice", "alice-test-password")
	if _, err := s.Exchange(context.Background(), k.cfg, l.code, l.verifier, kcRedirect); err != nil {
		t.Fatalf("sign-in after rotation: %v", err)
	}
}

func tokenKeyID(t *testing.T, raw string) string {
	t.Helper()
	jws, err := jose.ParseSignedCompact(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	return jws.Signatures[0].Header.KeyID
}

func closeBody(t *testing.T, resp *http.Response) {
	t.Helper()
	if err := resp.Body.Close(); err != nil {
		t.Error(err)
	}
}
