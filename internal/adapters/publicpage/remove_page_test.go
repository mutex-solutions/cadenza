package publicpage

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// removal is a public page of Ana's on this server and the people who try to
// take it down.
type removal struct {
	pages              *Pages
	page, ask          string
	anaToken, baoToken string
	// off switches the page off.
	off func(t *testing.T)
}

func newRemoval(t *testing.T) *removal {
	t.Helper()
	e := testkit.New(t)
	ctx := context.Background()
	ana, anaToken := e.Public(t)
	_, baoToken := e.Person(t, "bao")
	_, actor := e.Session(t, e.Machine(t, "vm"), "session-1")
	out, err := e.Library.Show(ctx, actor, library.ShowInput{Title: "Plan", Summary: "x", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{Template: "data-report", Data: json.RawMessage(reportData)}}})
	if err != nil {
		t.Fatal(err)
	}
	h, err := e.Sharing.PublishHere(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := e.Sharing.Publish(ctx, ana, out.ThreadID, sharing.PublishInput{HostID: h.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, slug, _ := strings.Cut(sent.Link, "/p/")
	return &removal{
		pages: New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session"}),
		page:  "/p/" + slug, ask: "/p/" + slug + "/remove", anaToken: anaToken, baoToken: baoToken,
		off: func(t *testing.T) {
			t.Helper()
			if _, err := e.Sharing.SetPage(ctx, ana, sent.ID, sharing.CopySetInput{On: new(false)}); err != nil {
				t.Fatal(err)
			}
		},
	}
}

// call sends one request as the session's person; a form makes it a post from
// this origin.
func (c *removal) call(path, session string, form url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "https://cadenza.test"+path, nil)
	if form != nil {
		r = httptest.NewRequest(http.MethodPost, "https://cadenza.test"+path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "https://cadenza.test")
	}
	if session != "" {
		r.AddCookie(&http.Cookie{Name: "cadenza_session", Value: session, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	for _, k := range cookies {
		r.AddCookie(k)
	}
	w := httptest.NewRecorder()
	c.pages.ServeHTTP(w, r)
	return w
}

// Visitors and other people get no control to take a public page down.
func TestPublicPageOffersRemoveOnlyToItsAccount(t *testing.T) {
	c := newRemoval(t)
	for _, session := range []string{"", c.baoToken} {
		if w := c.call(c.page, session, nil, nil); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Unpublish") {
			t.Fatalf("a page not theirs offers Unpublish: %d", w.Code)
		}
		if w := c.call(c.ask, session, nil, nil); w.Code != http.StatusNotFound {
			t.Fatalf("the question for a page not theirs: %d", w.Code)
		}
	}
	if w := c.call(c.page, c.anaToken, nil, nil); !strings.Contains(w.Body.String(), `<a href="`+c.ask+`" rel="nofollow">Unpublish</a>`) {
		t.Fatalf("the account's own page lacks Unpublish: %s", w.Body.String())
	}
}

// The account a public page was published to takes it down on the page
// itself, after a question.
func TestPublicPageRemovedByItsAccount(t *testing.T) {
	c := newRemoval(t)
	w := c.call(c.ask, c.anaToken, nil, nil)
	m := csrfField.FindStringSubmatch(w.Body.String())
	if w.Code != http.StatusOK || m == nil || !strings.Contains(w.Body.String(), "stops working for everyone") ||
		!strings.Contains(w.Body.String(), ">Unpublish</button>") {
		t.Fatalf("question %d: %s", w.Code, w.Body.String())
	}
	form, cookies := url.Values{"csrf": {m[1]}}, w.Result().Cookies()
	if w := c.call(c.ask, c.anaToken, url.Values{"csrf": {"wrong"}}, cookies); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "press Unpublish.") {
		t.Fatalf("a post without the page's token: %d", w.Code)
	}
	if w := c.call(c.ask, c.baoToken, form, cookies); w.Code != http.StatusNotFound {
		t.Fatalf("someone else's post: %d", w.Code)
	}
	if w := c.call(c.page, "", nil, nil); w.Code != http.StatusOK {
		t.Fatalf("the page went down early: %d", w.Code)
	}
	if w := c.call(c.ask, c.anaToken, form, cookies); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Page unpublished") {
		t.Fatalf("remove %d: %s", w.Code, w.Body.String())
	}
	if w := c.call(c.page, "", nil, nil); w.Code != http.StatusNotFound {
		t.Fatalf("the removed page still answers %d", w.Code)
	}
}

// A page that is switched off is closed already: the account it belongs to
// is offered to remove it, not to unpublish it once more.
func TestClosedPublicPageOffersToRemoveIt(t *testing.T) {
	c := newRemoval(t)
	c.off(t)
	for _, session := range []string{"", c.baoToken} {
		if w := c.call(c.page, session, nil, nil); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "Remove") {
			t.Fatalf("a closed page not theirs %d: %s", w.Code, w.Body.String())
		}
	}
	w := c.call(c.page, c.anaToken, nil, nil)
	if body := w.Body.String(); !strings.Contains(body, `rel="nofollow">Remove this page</a>`) || strings.Contains(body, "Unpublish") {
		t.Fatalf("the closed page: %s", body)
	}
	w = c.call(c.ask, c.anaToken, nil, nil)
	m := csrfField.FindStringSubmatch(w.Body.String())
	if body := w.Body.String(); m == nil || !strings.Contains(body, "Remove this page?") || !strings.Contains(body, ">Remove this page</button>") ||
		!strings.Contains(body, "is closed already") || strings.Contains(body, "npublish") {
		t.Fatalf("the question: %s", body)
	}
	cookies := w.Result().Cookies()
	if w := c.call(c.ask, c.anaToken, url.Values{"csrf": {"wrong"}}, cookies); !strings.Contains(w.Body.String(), "press Remove this page.") {
		t.Fatalf("a post without the page's token: %s", w.Body.String())
	}
	if w := c.call(c.ask, c.anaToken, url.Values{"csrf": {m[1]}}, cookies); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Page removed") {
		t.Fatalf("remove %d: %s", w.Code, w.Body.String())
	}
	if w := c.call(c.page, c.anaToken, nil, nil); w.Code != http.StatusNotFound {
		t.Fatalf("the removed page still answers %d", w.Code)
	}
}
