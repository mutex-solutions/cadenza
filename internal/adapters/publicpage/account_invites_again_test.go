package publicpage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// get opens a page of the server in the browser that opened the invite.
func (c *accountInvite) get(path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", c.e.BaseURL+path, nil)
	for _, ck := range c.csrfCookie {
		r.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	c.pages.ServeHTTP(w, r)
	return w
}

// "Check your email" is a page of its own: loading it again asks for nothing.
func TestAccountInviteCheckYourEmailCanBeReloaded(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	w := c.post(c.e.BaseURL, c.csrf)
	to := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(to, "/invite/") || strings.Contains(to, c.token) {
		t.Fatalf("accept answers %d to %q, want a redirect to a page without the invite's secret", w.Code, to)
	}
	for range 2 {
		if p := c.get(to); p.Code != http.StatusOK || !strings.Contains(p.Body.String(), "<h1>Check your email</h1>") {
			t.Fatalf("the page after it: %d %s", p.Code, p.Body.String())
		}
	}
	if n := len(c.e.SigninMail.Sent()); n != 1 {
		t.Errorf("%d emails, want 1", n)
	}
}

// Pressing twice, or going back and pressing again, sends one email, and its
// link works. Later a new email replaces the one that didn't come.
func TestAccountInviteAskedTwiceKeepsTheFirstLink(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	first := c.post(c.e.BaseURL, c.csrf)
	c.e.Clock.Advance(29 * time.Second)
	// The second press leaves before the first one's answer, with the cookies of the page.
	if again := c.post(c.e.BaseURL, c.csrf); again.Code != first.Code || again.Header().Get("Location") != first.Header().Get("Location") {
		t.Fatalf("asked again: %d, want the first answer, %d", again.Code, first.Code)
	}
	sent := c.e.SigninMail.Sent()
	if len(sent) != 1 {
		t.Fatalf("%d emails, want 1", len(sent))
	}
	link, _ := emailLinkToken(t, sent[0].Text)

	c.e.Clock.Advance(time.Second)
	c.post(c.e.BaseURL, c.csrf)
	if sent = c.e.SigninMail.Sent(); len(sent) != 2 {
		t.Fatalf("%d emails half a minute later, want 2", len(sent))
	}
	browser := access.Client{Binding: responseCookie(first, "__Host-cadenza_signin")}
	if _, err := c.e.Signin.EmailLinkFinish(t.Context(), browser, link); err == nil {
		t.Error("the replaced link still works")
	}
	link, _ = emailLinkToken(t, sent[1].Text)
	if _, err := c.e.Signin.EmailLinkFinish(t.Context(), browser, link); err != nil {
		t.Fatalf("the newest link: %v", err)
	}
}

// An invite opened again after joining leads to sign-in, with no new secret in the address.
func TestUsedAccountInviteOffersSignIn(t *testing.T) {
	c := newAccountInvite(t, account.RoleAdmin)
	finishInviteSignUp(t, c, c.post(c.e.BaseURL, c.csrf))
	w := c.get(account.InvitePath + c.token)
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `<a class="go" rel="noreferrer" href="/signin">Sign in</a>`) {
		t.Fatalf("a used invite: %d %s", w.Code, w.Body.String())
	}
}

// Only an invite somebody joined with speaks of having joined; one that ran
// out or was cancelled says whom to ask.
func TestOverAccountInviteSaysWhatToDo(t *testing.T) {
	const signIn, ask = "If you already joined, sign in.", "Ask whoever invited you for a new one."
	for name, end := range map[string]func(t *testing.T, c *accountInvite){
		"used": func(t *testing.T, c *accountInvite) { finishInviteSignUp(t, c, c.post(c.e.BaseURL, c.csrf)) },
		"used, and its time is over": func(t *testing.T, c *accountInvite) {
			finishInviteSignUp(t, c, c.post(c.e.BaseURL, c.csrf))
			c.e.Clock.Advance(account.InviteTTL)
		},
		"ran out": func(_ *testing.T, c *accountInvite) { c.e.Clock.Advance(account.InviteTTL) },
		"cancelled": func(t *testing.T, c *accountInvite) {
			list, err := c.e.Accounts.Invites(t.Context())
			if err != nil || len(list.Invites) != 1 {
				t.Fatalf("invites: %+v %v", list, err)
			}
			if err := c.e.Accounts.RevokeInvite(t.Context(), c.owner, list.Invites[0].ID); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newAccountInvite(t, account.RoleAdmin)
			end(t, c)
			want, not := ask, signIn
			pages := map[string]*httptest.ResponseRecorder{"opened": c.get(account.InvitePath + c.token)}
			if strings.HasPrefix(name, "used") {
				want, not = signIn, ask
				pages["pressed in a tab that was open before"] = c.post(c.e.BaseURL, c.csrf)
			}
			for what, w := range pages {
				_, body, _ := strings.Cut(w.Body.String(), "<body>")
				if w.Code != http.StatusNotFound || !strings.Contains(body, "<h1>This invite doesn&#39;t work any more</h1>") ||
					strings.Count(body, want) != 1 || strings.Contains(body, not) {
					t.Errorf("%s: %d, want %q once: %s", what, w.Code, want, body)
				}
			}
		})
	}
}
