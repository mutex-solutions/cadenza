package publicpage

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// stopChoice is the choice the invite email names, as a link on the page.
var stopChoice = regexp.MustCompile(`<a href="([^"]+)">Stop all invites to this address</a>`)

// The invite email says to open the link and choose "Stop all invites to this
// address": the page has that choice, asks first, and then nobody can invite
// the address again.
func TestAccountInvitePageStopsAllInvites(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	stopFromPage(t, c, c.body)
}

// An invite that ran out still has the choice: the email was still sent.
func TestExpiredAccountInvitePageStopsAllInvites(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	c.e.Clock.Advance(account.InviteTTL + time.Hour)
	rec := httptest.NewRecorder()
	c.pages.ServeHTTP(rec, httptest.NewRequest("GET", c.e.BaseURL+account.InvitePath+c.token, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("an expired invite: %d", rec.Code)
	}
	stopFromPage(t, c, rec.Body.String())
}

func stopFromPage(t *testing.T, c *accountInvite, body string) {
	t.Helper()
	link := stopChoice.FindStringSubmatch(body)
	if link == nil {
		t.Fatalf("the page doesn't offer to stop all invites: %s", body)
	}
	asked := httptest.NewRecorder()
	r := httptest.NewRequest("GET", c.e.BaseURL+html.UnescapeString(link[1]), nil)
	for _, ck := range c.csrfCookie {
		r.AddCookie(ck)
	}
	c.pages.ServeHTTP(asked, r)
	if asked.Code != http.StatusOK || !strings.Contains(asked.Body.String(), ">Stop all invites</button>") {
		t.Fatalf("the question before stopping: %d %s", asked.Code, asked.Body.String())
	}
	if !strings.Contains(asked.Body.String(), "<p>Nobody on this server will be able to invite this email address.</p>") {
		t.Errorf("the question says: %s", asked.Body.String())
	}
	if stopped, err := c.e.Accounts.InvitesStopped(t.Context(), "mai@acme.dev"); err != nil || stopped {
		t.Fatalf("opening the question stopped the invites: %v %v", stopped, err)
	}

	form := url.Values{"token": {c.token}, "csrf": {c.csrf}}
	r = httptest.NewRequest("POST", c.e.BaseURL+"/invites/stop", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", c.e.BaseURL)
	for _, ck := range c.csrfCookie {
		r.AddCookie(ck)
	}
	done := httptest.NewRecorder()
	c.pages.ServeHTTP(done, r)
	if done.Code != http.StatusOK || !strings.Contains(done.Body.String(), "Invites stopped") {
		t.Fatalf("stopping: %d %s", done.Code, done.Body.String())
	}
	if !strings.Contains(done.Body.String(), "<p>You won&#39;t get invites from this server.</p>") {
		t.Errorf("the page after stopping says: %s", done.Body.String())
	}
	owner, _ := c.e.Owner(t)
	if _, err := c.e.Accounts.Invite(t.Context(), owner, account.InviteInput{Email: "mai@acme.dev"}); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("inviting the address again: %v", err)
	}
}

// Stopping invites is limited per address like signing up by one, and counted
// apart from it.
func TestStoppingInvitesIsRateLimited(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	stop := func(ip string) *httptest.ResponseRecorder {
		form := url.Values{"token": {c.token}, "csrf": {c.csrf}}
		r := httptest.NewRequest("POST", c.e.BaseURL+"/invites/stop", strings.NewReader(form.Encode()))
		r.RemoteAddr = ip + ":1234"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", c.e.BaseURL)
		for _, ck := range c.csrfCookie {
			r.AddCookie(ck)
		}
		w := httptest.NewRecorder()
		c.pages.ServeHTTP(w, r)
		return w
	}
	for range invitesPerMinute {
		c.post(c.e.BaseURL, c.csrf)
	}
	for i := range invitesPerMinute {
		if w := stop("192.0.2.1"); w.Code != http.StatusOK {
			t.Fatalf("stop %d: %d", i, w.Code)
		}
	}
	if w := stop("192.0.2.1"); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "60" {
		t.Fatalf("over the limit: %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := stop("192.0.2.2"); w.Code != http.StatusOK {
		t.Fatalf("another address: %d", w.Code)
	}
}
