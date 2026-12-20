package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
)

const otherApp = "https://web.example.org"

// tokenServer is a fresh Public server with its owner, and the owner's token.
func tokenServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	cfg, err := LoadConfig(env(composePublicEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	return srv, setupPublicOwner(t, srv)
}

// A web app on any origin may call the API with a Bearer token, never with
// cookies: the answer is readable there (no credentials), the preflight
// allows the token headers for a while, and a cookie without a token from
// that origin is refused (S2 multi-source web app).
func TestWebAppsCallWithTokensOnly(t *testing.T) {
	srv, token := tokenServer(t)
	pre := do(t, http.MethodOptions, srv.URL+"/api/v1/library", "Origin", otherApp, "Access-Control-Request-Method", "GET",
		"Access-Control-Request-Headers", "authorization")
	if pre.StatusCode != http.StatusNoContent || pre.Header.Get("Access-Control-Allow-Origin") != otherApp ||
		pre.Header.Get("Access-Control-Allow-Credentials") != "" || pre.Header.Get("Access-Control-Max-Age") != corsMaxAge ||
		!strings.Contains(pre.Header.Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("preflight: %d %v", pre.StatusCode, pre.Header)
	}
	lib := do(t, http.MethodGet, srv.URL+"/api/v1/library", "Origin", otherApp, "Authorization", "Bearer "+token)
	if lib.StatusCode != http.StatusOK || lib.Header.Get("Access-Control-Allow-Origin") != otherApp ||
		lib.Header.Get("Access-Control-Allow-Credentials") != "" || !strings.Contains(lib.Header.Get("Access-Control-Expose-Headers"), "Retry-After") {
		t.Fatalf("a token read: %d %v", lib.StatusCode, lib.Header)
	}
	star := do(t, http.MethodPost, srv.URL+"/api/v1/threads/t_none/read", "Origin", otherApp, "Authorization", "Bearer "+token,
		"Content-Type", "application/json", "Sec-Fetch-Site", "cross-site")
	if star.StatusCode == http.StatusForbidden || star.Header.Get("Access-Control-Allow-Origin") != otherApp {
		t.Fatalf("a token write: %d %v", star.StatusCode, star.Header)
	}
}

// The session cookie from another site, without a token: no CORS, and a
// write is refused; redeeming an app's sign-in needs no credentials.
func TestWebAppsNeverUseCookies(t *testing.T) {
	srv, token := tokenServer(t)
	for _, name := range []string{"cadenza_session", "__Host-cadenza_session"} {
		cookie := do(t, http.MethodPost, srv.URL+"/api/v1/threads/t_none/read", "Origin", otherApp, "Cookie", name+"="+token,
			"Content-Type", "application/json", "Sec-Fetch-Site", "cross-site")
		if cookie.StatusCode != http.StatusForbidden || cookie.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("a cookie write from another site: %d %v", cookie.StatusCode, cookie.Header)
		}
		read := do(t, http.MethodGet, srv.URL+"/api/v1/library", "Origin", otherApp, "Cookie", name+"="+token)
		if read.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("a cookie read from another site is readable: %v", read.Header)
		}
	}
	// Redeeming or renewing an app's sign-in needs no credentials.
	if res := do(t, http.MethodPost, srv.URL+"/api/v1/auth/app/token", "Origin", otherApp, "Content-Type", "application/json",
		"Sec-Fetch-Site", "cross-site"); res.StatusCode == http.StatusForbidden || res.Header.Get("Access-Control-Allow-Origin") != otherApp {
		t.Fatalf("app token: %d %v", res.StatusCode, res.Header)
	}
}

// A token from one server means nothing on another.
func TestTokensBelongToTheirServer(t *testing.T) {
	_, token := tokenServer(t)
	other, _ := tokenServer(t)
	if res := do(t, http.MethodGet, other.URL+"/api/v1/library", "Origin", otherApp, "Authorization", "Bearer "+token); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("server A's token on server B: %d", res.StatusCode)
	}
}

// CADENZA_WEB_SOURCES says whether this server's own web app may add other
// servers: off by default in Public mode, on in Local mode, either way when
// set, and anything else is refused.
func TestWebSourcesSetting(t *testing.T) {
	for _, c := range []struct {
		vars map[string]string
		want bool
	}{
		{map[string]string{"CADENZA_MODE": "public", "CADENZA_PUBLIC_URL": "https://cadenza.example.com"}, false},
		{map[string]string{"CADENZA_MODE": "local"}, true},
		{map[string]string{"CADENZA_MODE": "public", "CADENZA_PUBLIC_URL": "https://cadenza.example.com", "CADENZA_WEB_SOURCES": "on"}, true},
		{map[string]string{"CADENZA_MODE": "local", "CADENZA_WEB_SOURCES": "OFF"}, false},
	} {
		c.vars["CADENZA_DATA_DIR"] = t.TempDir()
		cfg, err := LoadConfig(env(c.vars))
		if err != nil || cfg.WebSources != c.want {
			t.Errorf("%v: web sources %v, %v", c.vars, cfg.WebSources, err)
		}
	}
	if _, err := LoadConfig(env(map[string]string{"CADENZA_WEB_SOURCES": "yes"})); err == nil {
		t.Error("a bad value was accepted")
	}
	srv, _ := tokenServer(t)
	res, err := http.Get(srv.URL + "/api/v1/version")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var v struct {
		WebSources *bool `json:"web_sources"`
	}
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil || v.WebSources == nil || *v.WebSources {
		t.Fatalf("version web_sources: %v %v", v.WebSources, err)
	}
}

// A site the person has open can't set up a fresh Local server on their
// computer: a made-up Bearer header doesn't get past the origin check on an
// endpoint that needs no credentials, and a cross-site request is never the
// server's own computer (review of #205, P0).
func TestOtherSitesCantSetUpThroughABearerHeader(t *testing.T) {
	m := composePublicEnv(t)
	m["CADENZA_MODE"] = "local"
	m["CADENZA_PUBLIC_URL"] = "http://localhost:8080"
	cfg, err := LoadConfig(env(m))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	setup := func(headers ...string) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/setup", strings.NewReader(`{"password":"a long enough password 123"}`))
		req.Host = "localhost:8080"
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.Header.Get("Access-Control-Allow-Credentials") != "" {
			t.Fatalf("credentials allowed for %v", headers)
		}
		return res.StatusCode
	}
	for _, h := range [][]string{
		{"Origin", "https://evil.example", "Authorization", "Bearer x"},
		{"Origin", "https://evil.example", "Authorization", "Bearer x", "Sec-Fetch-Site", "cross-site"},
		{"Sec-Fetch-Site", "cross-site", "Authorization", "Bearer x"},
	} {
		if st := setup(h...); st != http.StatusForbidden {
			t.Fatalf("cross-site setup with %v: %d", h, st)
		}
	}
	if st := setup(); st != http.StatusOK {
		t.Fatalf("setup on the server's own computer: %d", st)
	}
}

// A signed disk upload from another web app's origin passes like a signed
// read: the signature is the credential (review of #205).
func TestSignedDiskUploadsAreTokenOnly(t *testing.T) {
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPut} {
		r := httptest.NewRequest(m, diskblob.PathPrefix+"sha256/ab", nil)
		if !tokenOnly(r) {
			t.Fatalf("%s of a signed file is not token-only", m)
		}
	}
	if tokenOnly(httptest.NewRequest(http.MethodDelete, diskblob.PathPrefix+"x", nil)) {
		t.Fatal("DELETE passed as token-only")
	}
}
