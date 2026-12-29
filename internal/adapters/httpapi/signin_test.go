package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// browserHarness is the API over TLS, as browsers see it in production, with
// a browser that keeps cookies.
type browserHarness struct {
	*testkit.Env
	srv    *httptest.Server
	client *http.Client
}

func newBrowser(t *testing.T) *browserHarness {
	t.Helper()
	e := testkit.New(t)
	api := httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Permission: e.Permission, Files: e.Files,
		Catalog: e.Catalog, Notify: e.Notify, Events: e.Store.Events(), Bus: e.Bus, Clock: e.Clock,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test", MinCLIVersion: "0.1.0", SecureCookies: true,
		WebOrigins: []string{webOrigin}})
	srv := httptest.NewTLSServer(api)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Transport: srv.Client().Transport, Jar: jar}
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	return &browserHarness{Env: e, srv: srv, client: c}
}

// do sends a JSON request from the browser with extra headers.
func (b *browserHarness) do(t *testing.T, method, path string, in any, headers map[string]string) *http.Response {
	t.Helper()
	var body io.Reader
	if in != nil {
		raw, _ := json.Marshal(in)
		body = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, b.srv.URL+path, body)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := b.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func (b *browserHarness) cookie(name string) *http.Cookie {
	u, _ := url.Parse(b.srv.URL)
	for _, c := range b.client.Jar.Cookies(u) {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func cookieNamed(res *http.Response, name string) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestSessionCookieFlags(t *testing.T) {
	b := newBrowser(t)
	res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil)
	if res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	s := cookieNamed(res, "__Host-cadenza_session")
	if s == nil || !s.HttpOnly || !s.Secure || s.SameSite != http.SameSiteLaxMode || s.Path != "/" || s.Domain != "" {
		t.Fatalf("session cookie = %+v", s)
	}
	c := cookieNamed(res, "__Host-cadenza_csrf")
	if c == nil || c.HttpOnly || !c.Secure {
		t.Fatalf("the csrf cookie is readable by the web app and Secure: %+v", c)
	}
}

// Over HTTPS the session cookie has the __Host- prefix; the old unprefixed
// name is not accepted even with a valid token.
func TestUnprefixedSessionCookieIsRefused(t *testing.T) {
	b := newBrowser(t)
	if res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil); res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	tok := b.cookie("__Host-cadenza_session")
	if tok == nil {
		t.Fatal("no __Host- session cookie")
	}
	req, _ := http.NewRequest("GET", b.srv.URL+"/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: httpapi.CookieName, Value: tok.Value, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"})
	res, err := (&http.Client{Transport: b.client.Transport}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("an unprefixed session cookie was accepted: %d", res.StatusCode)
	}
	req, _ = http.NewRequest("GET", b.srv.URL+"/api/v1/me", nil)
	req.AddCookie(tok)
	res, err = (&http.Client{Transport: b.client.Transport}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("the __Host- session cookie was refused: %d", res.StatusCode)
	}
}

func TestChangesWithTheCookieNeedTheCSRFValue(t *testing.T) {
	b := newBrowser(t)
	b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil)
	if res := b.do(t, "GET", "/api/v1/auth/devices", nil, nil); res.StatusCode != 200 {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("reading needs no CSRF value: %d %s", res.StatusCode, raw)
	}
	if res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("a change without the CSRF value must be refused: %d", res.StatusCode)
	}
	if res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: "guess"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("a wrong CSRF value must be refused: %d", res.StatusCode)
	}
	csrf := b.cookie("__Host-cadenza_csrf").Value
	res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: csrf, "Sec-Fetch-Site": "cross-site"})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("a cross-site request must be refused: %d", res.StatusCode)
	}
	res = b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: csrf, "Origin": "https://evil.example.com"})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("another origin must be refused: %d", res.StatusCode)
	}
	if res := b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, map[string]string{httpapi.HeaderCSRF: csrf}); res.StatusCode != 200 {
		t.Fatalf("with the CSRF value the change goes through: %d", res.StatusCode)
	}
}

func TestLoginFromAnotherSiteIsRefused(t *testing.T) {
	b := newBrowser(t)
	res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("login CSRF: %d", res.StatusCode)
	}
}

func TestEmailLinkIsBoundToTheBrowser(t *testing.T) {
	b := newBrowser(t)
	if res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil); res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	csrf := map[string]string{httpapi.HeaderCSRF: b.cookie("__Host-cadenza_csrf").Value}
	p := b.owner(t)
	if err := b.Signin.SetEmail(ctx, p.Owner, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	sent := b.SigninMail.Sent()
	if len(sent) != 1 || !strings.Contains(sent[0].Text, access.EmailVerifyPath) {
		t.Fatalf("verification mail = %+v", sent)
	}
	_, tok, _ := strings.Cut(sent[0].Text, "#token=")
	tok = strings.Fields(tok)[0]
	if res := b.do(t, "POST", "/api/v1/auth/email/verify", spec.EmailVerifyInput{Token: tok}, csrf); res.StatusCode != 200 {
		t.Fatalf("verify email: %d", res.StatusCode)
	}
	known := b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: "me@example.com"}, nil)
	unknown := b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: "nobody@example.com"}, nil)
	if unknown.StatusCode != 200 || known.StatusCode != 200 {
		t.Fatalf("the same answer either way: %d %d", unknown.StatusCode, known.StatusCode)
	}
	bind := cookieNamed(known, "__Host-cadenza_signin")
	if bind == nil || !bind.HttpOnly {
		t.Fatalf("asking for a link sets the sign-in cookie: %+v", bind)
	}
	sent = b.SigninMail.Sent()
	if len(sent) != 2 || !strings.Contains(sent[1].Text, access.EmailLinkPath) {
		t.Fatalf("sign-in mail = %+v", sent)
	}
	_, tok, _ = strings.Cut(sent[1].Text, "#token=")
	tok = strings.Fields(tok)[0]
	res := b.anotherBrowserFinish(t, tok)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("another browser can't use the link: %d", res.StatusCode)
	}
}

// A verification link sent to an address someone else added cannot verify
// it without being signed in to that account.
func TestEmailVerificationNeedsASession(t *testing.T) {
	b := newBrowser(t)
	p := b.owner(t)
	if err := b.Signin.SetEmail(ctx, p.Owner, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	_, tok, _ := strings.Cut(b.SigninMail.Sent()[0].Text, "#token=")
	tok = strings.Fields(tok)[0]
	if res := b.do(t, "POST", "/api/v1/auth/email/verify", spec.EmailVerifyInput{Token: tok}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a signed-out verification: %d", res.StatusCode)
	}
	if res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil); res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	csrf := map[string]string{httpapi.HeaderCSRF: b.cookie("__Host-cadenza_csrf").Value}
	if res := b.do(t, "POST", "/api/v1/auth/email/verify", spec.EmailVerifyInput{Token: tok}, csrf); res.StatusCode != 200 {
		t.Fatalf("verification after signing in: %d", res.StatusCode)
	}
}

func TestEmailVerificationShowsPendingOverHTTP(t *testing.T) {
	b := newBrowser(t)
	if res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil); res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	csrf := b.cookie("__Host-cadenza_csrf").Value
	headers := map[string]string{httpapi.HeaderCSRF: csrf}
	if res := b.do(t, "POST", "/api/v1/auth/email-address", spec.EmailAddressInput{Email: "new@example.com"}, headers); res.StatusCode != 200 {
		t.Fatalf("email-address: %d", res.StatusCode)
	}
	res := b.do(t, "GET", "/api/v1/me", nil, nil)
	var me spec.Me
	if err := json.NewDecoder(res.Body).Decode(&me); err != nil {
		t.Fatal(err)
	}
	if me.Email != "" || me.PendingEmail != "new@example.com" {
		t.Fatalf("me with pending email = %+v", me)
	}
	if res := b.do(t, "POST", "/api/v1/auth/email/verify/resend", nil, headers); res.StatusCode != 200 {
		t.Fatalf("resend: %d", res.StatusCode)
	}
	if sent := b.SigninMail.Sent(); len(sent) != 2 || sent[1].To != "new@example.com" {
		t.Fatalf("verification mails = %+v", sent)
	}
}

// anotherBrowserFinish finishes an email link without this browser's cookies.
func (b *browserHarness) anotherBrowserFinish(t *testing.T, tok string) *http.Response {
	t.Helper()
	raw, _ := json.Marshal(spec.EmailLinkFinishInput{Token: tok})
	req, _ := http.NewRequest("POST", b.srv.URL+"/api/v1/auth/email/finish", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Transport: b.client.Transport}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// owner signs the owner in through the service and returns them.
func (b *browserHarness) owner(t *testing.T) *accessdomain.Principal {
	t.Helper()
	g, _, err := b.Signin.PasswordLogin(ctx, access.Client{}, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	p, err := b.Access.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSigninAttemptsAreLimitedPerAddress(t *testing.T) {
	b := newBrowser(t)
	var last int
	for range 11 {
		last = b.do(t, "POST", "/api/v1/auth/recovery", spec.RecoveryInput{Code: "aaaaa-aaaaa"}, nil).StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("the 11th attempt in a minute is slowed down: %d", last)
	}
}

// The address the browser comes back to carries a code: its words are the web app's.
func TestSSOCallbackFailureGoesToTheSigninPageWithACode(t *testing.T) {
	b := newBrowser(t)
	mux := http.NewServeMux()
	api := httpapi.New(httpapi.Deps{Access: b.Access, Signin: b.Signin, Library: b.Library, Sharing: b.Sharing, Permission: b.Permission, Files: b.Files,
		Catalog: b.Catalog, Notify: b.Notify, Events: b.Store.Events(), Bus: b.Bus, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test", MinCLIVersion: "0.1.0"})
	mux.HandleFunc("GET "+access.SSOCallbackPath, api.SSOCallback)
	for query, want := range map[string]string{
		"?state=forged&code=x":       kernel.ReasonSigninUsed,
		"?error=Call+555+0100+today": kernel.ReasonSSORefused,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", access.SSOCallbackPath+query, nil))
		loc := rec.Header().Get("Location")
		if rec.Code != http.StatusSeeOther || loc != "/signin?error="+want || cookieNamed(rec.Result(), "cadenza_session") != nil {
			t.Errorf("%s signs nobody in: %d %q, want the code %s", query, rec.Code, loc, want)
		}
	}
}
