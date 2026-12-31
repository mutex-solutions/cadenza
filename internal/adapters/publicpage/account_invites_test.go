package publicpage

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// accountInvite is an open invite's page, its CSRF value and the cookie the
// browser got with it.
type accountInvite struct {
	e          *testkit.Env
	owner      kernel.OwnerID
	pages      *Pages
	token      string
	body       string
	csrf       string
	csrfCookie []*http.Cookie
	csp        string
}

func newAccountInvite(t *testing.T, role string) *accountInvite {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Public(t)
	out, err := e.Accounts.Invite(context.Background(), owner, account.InviteInput{Email: "mai@acme.dev", Role: role})
	if err != nil {
		t.Fatal(err)
	}
	c := &accountInvite{e: e, owner: owner, pages: newInvitePages(e), token: strings.TrimPrefix(out.Link, e.BaseURL+account.InvitePath)}
	c.open(t)
	return c
}

// open loads the invite page and keeps its body, CSRF value, cookies and
// security policy.
func (c *accountInvite) open(t *testing.T) {
	t.Helper()
	rec := httptest.NewRecorder()
	c.pages.ServeHTTP(rec, httptest.NewRequest("GET", c.e.BaseURL+account.InvitePath+c.token, nil))
	csrf := csrfField.FindStringSubmatch(rec.Body.String())
	if rec.Code != http.StatusOK || csrf == nil {
		t.Fatalf("invite page %d: %s", rec.Code, rec.Body.String())
	}
	c.body, c.csrf, c.csrfCookie, c.csp = rec.Body.String(), csrf[1], rec.Result().Cookies(), rec.Header().Get("Content-Security-Policy")
}

func (c *accountInvite) post(origin, csrf string) *httptest.ResponseRecorder {
	return c.postWith(origin, csrf, "")
}

// postWith posts the invite form with a Turnstile token ("" for none).
func (c *accountInvite) postWith(origin, csrf, turnstile string) *httptest.ResponseRecorder {
	form := url.Values{"token": {c.token}}
	if csrf != "" {
		form.Set("csrf", csrf)
	}
	if turnstile != "" {
		form.Set("cf-turnstile-response", turnstile)
	}
	r := httptest.NewRequest("POST", c.e.BaseURL+"/invite/accept", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	for _, ck := range c.csrfCookie {
		r.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	c.pages.ServeHTTP(w, r)
	return w
}

// An account invite link opens a script-free page whose CSRF form emails a
// sign-in link to the invited address; opening that link in the same
// browser makes the account and signs the person in.
func TestAccountInviteSignUp(t *testing.T) {
	c := newAccountInvite(t, account.RoleAdmin)
	if !strings.Contains(c.body, " UTC") {
		t.Error("missing UTC on the invitation expiry")
	}
	if !strings.Contains(c.body, "mai@acme.dev") || !strings.Contains(c.body, `action="/invite/accept"`) ||
		!strings.Contains(c.body, "value=\""+c.token+"\"") {
		t.Fatalf("invite page missing details or form: %s", c.body)
	}
	if w := c.post(c.e.BaseURL, ""); w.Code != http.StatusForbidden {
		t.Fatalf("accept without CSRF: %d", w.Code)
	}
	if w := c.post("https://evil.test", c.csrf); w.Code != http.StatusForbidden {
		t.Fatalf("accept from another origin: %d", w.Code)
	}
	if len(c.e.SigninMail.Sent()) != 0 {
		t.Fatal("a refused post sent an email")
	}
	w := c.post(c.e.BaseURL, c.csrf)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/invite/sent" {
		t.Fatalf("accept with CSRF: %d %s", w.Code, w.Body.String())
	}
	finishInviteSignUp(t, c, w)
}

// finishInviteSignUp opens the emailed sign-in link in the same browser and
// checks the new account and role.
func finishInviteSignUp(t *testing.T, c *accountInvite, w *httptest.ResponseRecorder) {
	t.Helper()
	sent := c.e.SigninMail.Sent()
	if len(sent) != 1 || sent[0].To != "mai@acme.dev" || !strings.Contains(sent[0].Text, access.EmailLinkPath+"#token=") {
		t.Fatalf("sign-in mail = %+v", sent)
	}
	binding := responseCookie(w, "__Host-cadenza_signin")
	if binding == "" {
		t.Fatal("the page did not set the browser binding cookie")
	}
	linkToken, inviteToken := emailLinkToken(t, sent[0].Text)
	if inviteToken != c.token {
		t.Fatalf("email link invite token = %q, want %q", inviteToken, c.token)
	}
	g, err := c.e.Signin.EmailLinkFinish(context.Background(), access.Client{Binding: binding, UserAgent: "Firefox"}, linkToken)
	if err != nil {
		t.Fatal(err)
	}
	if g.Device.Method != access.MethodEmail {
		t.Fatalf("method = %q", g.Device.Method)
	}
	a, err := c.e.Accounts.ByEmail(context.Background(), "mai@acme.dev")
	if err != nil || a.Role != account.RoleAdmin || a.ID != g.Device.Account {
		t.Fatalf("account = %+v %v (grant %+v)", a, err, g)
	}
	if _, err := c.e.Accounts.CheckInvite(context.Background(), c.token); err == nil {
		t.Fatal("the invite stayed open after the account was made")
	}
}

// emailLinkToken reads the sign-in token and invite token from the link in
// an invite email.
func emailLinkToken(t *testing.T, text string) (token, invite string) {
	t.Helper()
	for _, field := range strings.Fields(text) {
		u, err := url.Parse(field)
		if err != nil || !strings.HasSuffix(u.Path, access.EmailLinkPath) {
			continue
		}
		params, err := url.ParseQuery(u.Fragment)
		if err != nil {
			t.Fatalf("email link fragment %q: %v", u.Fragment, err)
		}
		return params.Get("token"), params.Get("invite")
	}
	t.Fatalf("no email link in %q", text)
	return "", ""
}

func responseCookie(w *httptest.ResponseRecorder, name string) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == name && c.HttpOnly && c.Secure {
			return c.Value
		}
	}
	return ""
}

func TestAccountInviteAfterEmailSignInIsDisabled(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	_, token := c.e.Owner(t)
	owner, err := c.e.Access.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.e.Signin.SetSettings(t.Context(), owner, access.SigninSettings{Passkey: true}); err != nil {
		t.Fatal(err)
	}
	w := c.post(c.e.BaseURL, c.csrf)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Email code") || strings.Contains(w.Body.String(), "set up email") {
		t.Errorf("expected the page to explain that email sign-in is off (status %d)", w.Code)
	}
}

func TestAccountInviteInvalidLink(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	pages := newInvitePages(e)
	rec := httptest.NewRecorder()
	pages.ServeHTTP(rec, httptest.NewRequest("GET", e.BaseURL+"/invite/cz_in_missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown invite link: %d", rec.Code)
	}
}

func newInvitePages(e *testkit.Env) *Pages {
	return New(Deps{Sharing: e.Sharing, Access: e.Access, Accounts: e.Accounts, Signin: e.Signin,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session",
		SigninCookie: "cadenza_signin", SecureCookies: true})
}
