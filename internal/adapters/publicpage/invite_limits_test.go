package publicpage

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// downHuman is Turnstile when Cloudflare can't be reached.
type downHuman struct{ calls int }

func (*downHuman) SiteKey() string { return "site-key" }

func (d *downHuman) Check(context.Context, string, string, string) error {
	d.calls++
	return kernel.Unavailable("the check that you're a person can't be reached right now")
}

// When Cloudflare is down the invite page says to try again (503), never
// that the person failed; and each client address gets a few sign-ups a
// minute before any check reaches Cloudflare.
func TestInviteHumanCheckOutageAndLimit(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	down := &downHuman{}
	c.pages.d.Human = down
	c.open(t)
	for i := range invitesPerMinute {
		if w := c.postWith(c.e.BaseURL, c.csrf, "person"); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("try %d with Cloudflare down: %d", i, w.Code)
		}
	}
	w := c.postWith(c.e.BaseURL, c.csrf, "person")
	if w.Code != http.StatusTooManyRequests || down.calls != invitesPerMinute || w.Header().Get("Retry-After") != "60" ||
		!strings.Contains(w.Body.String(), "Try again in 60 s") {
		t.Fatalf("over the limit: %d after %d checks, Retry-After %q", w.Code, down.calls, w.Header().Get("Retry-After"))
	}
}

// Every sign-up sets the browser's sign-in cookie again, so it outlives the
// emailed link it starts.
func TestInviteRefreshesTheBindingCookie(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	first := c.post(c.e.BaseURL, c.csrf)
	var got *http.Cookie
	for _, ck := range first.Result().Cookies() {
		if ck.Name == "__Host-cadenza_signin" {
			got = ck
		}
	}
	if got == nil {
		t.Fatal("no binding cookie on the first sign-up")
	}
	c.csrfCookie = append(c.csrfCookie, got)
	again := c.post(c.e.BaseURL, c.csrf)
	var second *http.Cookie
	for _, ck := range again.Result().Cookies() {
		if ck.Name == got.Name {
			second = ck
		}
	}
	if second == nil || second.Value != got.Value || second.MaxAge < 15*60 {
		t.Fatalf("binding cookie not set again: %+v", second)
	}
}
