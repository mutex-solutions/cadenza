package publicpage

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var csrfField = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

// A form posted from another site is refused before anything is read;
// the invite forms carry their token and post back to this server.
func TestInviteFormsAndOrigin(t *testing.T) {
	p := New(Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	req := httptest.NewRequest("POST", "https://cadenza.test/invites/stop", strings.NewReader("token=cz_in_x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://evil.test")
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("a cross-site post: %d", w.Code)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/invites/cz_in_abc", nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `value="cz_in_abc"`) || !strings.Contains(body, `action="/invites/claim"`) ||
		!csrfField.MatchString(body) {
		t.Fatalf("invite form %d: %s", w.Code, body)
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "script-src") {
		t.Fatalf("policy %q", csp)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/invites/stop?token=cz_in_s", nil))
	if body := w.Body.String(); !strings.Contains(body, `value="cz_in_s"`) || !csrfField.MatchString(body) ||
		w.Header().Get("X-Robots-Tag") == "" {
		t.Fatalf("stop form: %s", body)
	}

	csrf := csrfField.FindStringSubmatch(body)[1]
	post := func(origin, csrfValue string) int {
		form := url.Values{"token": {"cz_in_s"}, "csrf": {csrfValue}}
		r := httptest.NewRequest("POST", "https://cadenza.test/invites/stop", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w.Code
	}
	if code := post("https://cadenza.test", ""); code != http.StatusForbidden {
		t.Fatalf("a post without its CSRF token: %d", code)
	}
	if code := post("http://cadenza.test", csrf); code != http.StatusForbidden {
		t.Fatalf("a post from another scheme: %d", code)
	}
}

func TestSameOrigin(t *testing.T) {
	p := New(Deps{})
	for _, c := range []struct {
		origin, site string
		ok           bool
	}{
		{"", "", true}, {"https://cadenza.test", "", true}, {"https://cadenza.test:443", "", true},
		{"http://cadenza.test", "", false}, {"https://cadenza.test:8443", "", false}, {"https://evil.test", "", false}, {"%", "", false},
		// A same-origin form post from a page whose referrer policy hides the origin.
		{"null", "same-origin", true},
		// A sandboxed or opaque-origin frame, or no proof at all.
		{"null", "", false}, {"null", "cross-site", false}, {"null", "same-site", false}, {"null", "none", false},
		{"https://cadenza.test", "same-origin", true}, {"https://cadenza.test", "cross-site", false},
		{"", "cross-site", false}, {"", "same-site", false},
	} {
		r := httptest.NewRequest("POST", "https://cadenza.test/invites/claim", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		if p.sameOrigin(r) != c.ok {
			t.Errorf("Origin %q, Sec-Fetch-Site %q: want %v", c.origin, c.site, c.ok)
		}
	}
}

// The pages keep the Origin header on their own form posts: no-referrer
// would make browsers post "Origin: null", which the invite forms refuse.
func TestPagesKeepOriginOnTheirFormPosts(t *testing.T) {
	p := New(Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	w := httptest.NewRecorder()
	w.Header().Set("Referrer-Policy", "no-referrer") // what the server's outer layer sets
	p.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/invites/stop?token=cz_in_s", nil))
	if got := w.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Fatalf("Referrer-Policy %q", got)
	}
	if body := w.Body.String(); !strings.Contains(body, `<meta name="referrer" content="same-origin">`) ||
		strings.Contains(body, "no-referrer") {
		t.Fatalf("page: %s", body)
	}
}

// inviteClaim is one server with an invite waiting for dan, and the form
// token the invite page gave his browser.
type inviteClaim struct {
	*testkit.Env
	pages    *Pages
	token    string
	ana      kernel.OwnerID
	thread   string
	dan      kernel.OwnerID
	danToken string
	csrf     string
	cookies  []*http.Cookie
}

func newInviteClaim(t *testing.T) *inviteClaim {
	t.Helper()
	e := testkit.New(t)
	ctx := context.Background()
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	_, actor := e.Session(t, e.Machine(t, "vm"), "session-1")
	file := e.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	out, err := e.Library.Show(ctx, actor, library.ShowInput{Title: "Plan", Summary: "x", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sharing.Send(ctx, ana, out.ThreadID, sharing.SendInput{To: "new@acme.dev"}); err != nil {
		t.Fatal(err)
	}
	e.Sharing.FinishMail()
	_, rest, ok := strings.Cut(e.Mail.Last().Text, "/invites/")
	if !ok {
		t.Fatalf("no invite link in %q", e.Mail.Last().Text)
	}
	c := &inviteClaim{Env: e, ana: ana, thread: out.ThreadID, token: strings.Fields(rest)[0], pages: New(Deps{Sharing: e.Sharing, Access: e.Access,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session", SecureCookies: true})}
	c.dan, c.danToken = e.Member(t, "new@acme.dev", account.RoleMember)
	w := httptest.NewRecorder()
	c.pages.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/invites/"+c.token, nil))
	body := w.Body.String()
	m := csrfField.FindStringSubmatch(body)
	if w.Code != http.StatusOK || m == nil {
		t.Fatalf("invite form %d: %s", w.Code, body)
	}
	c.csrf, c.cookies = m[1], w.Result().Cookies()
	return c
}

func (c *inviteClaim) post(origin, csrf string) *httptest.ResponseRecorder {
	form := url.Values{"token": {c.token}}
	if csrf != "" {
		form.Set("csrf", csrf)
	}
	r := httptest.NewRequest("POST", "https://cadenza.test/invites/claim", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	// Over HTTPS the API sets the session as __Host-cadenza_session.
	r.AddCookie(&http.Cookie{Name: "__Host-cadenza_session", Value: c.danToken, Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Path: "/"})
	for _, ck := range c.cookies {
		r.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	c.pages.ServeHTTP(w, r)
	return w
}

// Collecting an invite from the form needs the CSRF token the form page
// gave the browser; without it, or from another origin, nothing is claimed.
func TestInviteClaimNeedsItsFormToken(t *testing.T) {
	c := newInviteClaim(t)
	ctx := context.Background()
	if w := c.post("https://cadenza.test", ""); w.Code != http.StatusForbidden {
		t.Fatalf("claim without its CSRF token: %d", w.Code)
	}
	if w := c.post("http://cadenza.test", c.csrf); w.Code != http.StatusForbidden {
		t.Fatalf("claim from another scheme: %d", w.Code)
	}
	if items, err := c.Sharing.Shared(ctx, c.dan, ""); err != nil || len(items.Items) != 0 {
		t.Fatalf("refused claims changed nothing: %+v %v", items, err)
	}
	w := c.post("https://cadenza.test", c.csrf)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/shared" {
		t.Fatalf("claim with its CSRF token: %d %q", w.Code, w.Header().Get("Location"))
	}
	if items, err := c.Sharing.Shared(ctx, c.dan, ""); err != nil || len(items.Items) != 1 {
		t.Fatalf("the claimed item: %+v %v", items, err)
	}
}

// Somebody signed in to another account hears why the invite doesn't open and
// what to do, not that something broke here.
func TestAnInviteToAnotherAddressSaysSo(t *testing.T) {
	c := newInviteClaim(t)
	_, c.danToken = c.Member(t, "other@acme.dev", account.RoleMember)
	w := c.post("https://cadenza.test", c.csrf)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "another address") {
		t.Errorf("claimed by another account: %d %s", w.Code, w.Body.String())
	}
}

// Who collects an invite to a public page lands where the page is: the library
// lists copies only.
func TestCollectingAPageLeadsToWhereItIs(t *testing.T) {
	c := newInviteClaim(t)
	ctx := context.Background()
	host, err := c.Sharing.PublishHere(ctx, c.ana)
	if err != nil {
		t.Fatal(err)
	}
	page, err := c.Sharing.Publish(ctx, c.ana, c.thread, sharing.PublishInput{HostID: host.ID})
	if err != nil {
		t.Fatal(err)
	}
	// The address is told while it has no account, so it gets an invite.
	if _, err := c.Sharing.TellPage(ctx, c.ana, page.ID, sharing.PageTellInput{To: "later@acme.dev"}); err != nil {
		t.Fatal(err)
	}
	c.Sharing.FinishMail()
	_, rest, _ := strings.Cut(c.Mail.Last().Text, "/invites/")
	c.token = strings.Fields(rest)[0]
	_, c.danToken = c.Member(t, "later@acme.dev", account.RoleMember)
	if w := c.post("https://cadenza.test", c.csrf); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/shared" {
		t.Errorf("collected: %d %q", w.Code, w.Header().Get("Location"))
	}
}
