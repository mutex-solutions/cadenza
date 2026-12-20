package httpapi_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The session cookie lasts until the session's hard limit, and a request
// that renews the session sets it again; the server checks the session's
// own end on every request.
func TestSessionCookieLastsAsLongAsARenewingSession(t *testing.T) {
	b := newBrowser(t)
	res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil)
	s := cookieNamed(res, "__Host-cadenza_session")
	if s == nil || s.MaxAge != int(accessdomain.WebSessionMaxAge/time.Second) {
		t.Fatalf("session cookie at sign-in = %+v", s)
	}
	if res := b.do(t, "GET", "/api/v1/me", nil, nil); cookieNamed(res, "__Host-cadenza_session") != nil {
		t.Fatal("a request that renews nothing sets the cookie again")
	}
	b.Clock.Advance(20 * 24 * time.Hour)
	res = b.do(t, "GET", "/api/v1/me", nil, nil)
	if res.StatusCode != 200 {
		t.Fatalf("me at day 20: %d", res.StatusCode)
	}
	again := cookieNamed(res, "__Host-cadenza_session")
	if again == nil || again.Value != s.Value || again.MaxAge != int((accessdomain.WebSessionMaxAge-20*24*time.Hour)/time.Second) {
		t.Fatalf("renewed cookie = %+v", again)
	}
	// Day 45: past the first 30 days, still signed in.
	b.Clock.Advance(25 * 24 * time.Hour)
	if res := b.do(t, "GET", "/api/v1/me", nil, nil); res.StatusCode != 200 {
		t.Fatalf("me at day 45: %d", res.StatusCode)
	}
}
