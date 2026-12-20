package httpapi_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// webOrigin is where the browser harness's web app is served in the hosted
// shape: another host than the API's.
const webOrigin = "https://app.example.com"

// The hosted shape serves the web app from its own host (#74): its changes
// pass the origin check, while every other origin is still refused.
func TestTheWebAppOriginMayMakeChanges(t *testing.T) {
	b := newBrowser(t)
	login := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"},
		map[string]string{"Origin": webOrigin, "Sec-Fetch-Site": "same-site"})
	if login.StatusCode != 200 {
		t.Fatalf("sign-in from the web app's host: %d", login.StatusCode)
	}
	csrf := b.cookie("__Host-cadenza_csrf").Value
	for _, site := range []string{"same-site", "cross-site"} {
		res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil,
			map[string]string{httpapi.HeaderCSRF: csrf, "Origin": webOrigin, "Sec-Fetch-Site": site})
		if res.StatusCode != 200 {
			t.Fatalf("a change from the web app's host (%s): %d", site, res.StatusCode)
		}
	}
	for _, o := range []string{"https://evil.example.com", "http://app.example.com", webOrigin + ".evil.com"} {
		res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: csrf, "Origin": o})
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("origin %s must be refused: %d", o, res.StatusCode)
		}
	}
}

// The server's own origin compares scheme and port too: another scheme on
// the same host is another origin.
func TestOwnOriginComparesSchemeAndPort(t *testing.T) {
	b := newBrowser(t)
	b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil)
	csrf := b.cookie("__Host-cadenza_csrf").Value
	u, err := url.Parse(b.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []string{"http://" + u.Host, "https://" + u.Hostname() + ":1"} {
		res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: csrf, "Origin": o})
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("origin %s must be refused: %d", o, res.StatusCode)
		}
	}
	res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: csrf, "Origin": "https://" + u.Host})
	if res.StatusCode != 200 {
		t.Fatalf("the server's own origin must pass: %d", res.StatusCode)
	}
}
