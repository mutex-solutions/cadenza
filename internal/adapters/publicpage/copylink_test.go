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
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// linkPage is a copy by link of Ana's, and a browser at its server.
type linkPage struct {
	*requestPage
	ana   kernel.OwnerID
	copy  sharing.SentCopy
	pages http.Handler
	as    string // the handle the form carries
}

func newLinkPage(t *testing.T, onePerson bool) *linkPage {
	t.Helper()
	ctx := context.Background()
	rp := newRequestPage(t)
	p, err := rp.Access.Authenticate(ctx, rp.anaToken)
	if err != nil {
		t.Fatal(err)
	}
	h, err := rp.Sharing.PublishHere(ctx, p.Owner)
	if err != nil {
		t.Fatal(err)
	}
	received, err := rp.Store.Sharing().GetCopyBySlug(ctx, rp.slug)
	if err != nil {
		t.Fatal(err)
	}
	c, err := rp.Sharing.CopyLink(ctx, p.Owner, received.Origin.ArtifactID, sharing.CopyLinkInput{HostID: h.ID, SendID: "press-0001", OnePerson: onePerson})
	if err != nil {
		t.Fatal(err)
	}
	return &linkPage{requestPage: rp, ana: p.Owner, copy: c, pages: New(Deps{Sharing: rp.Sharing, Access: rp.Access, PublicURL: "https://cadenza.test",
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session", AppURL: "https://app.cadenza.test/"})}
}

func (lp *linkPage) path() string { return strings.TrimPrefix(lp.copy.Link, lp.BaseURL) }

// ask makes one call; csrf is the form's token and the cookie with it.
func (lp *linkPage) ask(method, path, session, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://cadenza.test"+path, strings.NewReader(url.Values{"csrf": {csrf}, "as": {lp.as}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://cadenza.test")
	if session != "" {
		r.AddCookie(&http.Cookie{Name: "cadenza_session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	if csrf != "" {
		r.AddCookie(&http.Cookie{Name: inviteCSRFCookie, Value: csrf, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	w := httptest.NewRecorder()
	lp.pages.ServeHTTP(w, r)
	return w
}

// form opens the link and returns its form's token.
func (lp *linkPage) form(t *testing.T, session string) string {
	t.Helper()
	w := lp.ask("GET", lp.path(), session, "")
	m := csrfField.FindStringSubmatch(w.Body.String())
	if w.Code != http.StatusOK || m == nil {
		t.Fatalf("the link's page %d has no form: %s", w.Code, w.Body)
	}
	return m[1]
}

func TestALinksPageAsksBeforeItShowsTheCopy(t *testing.T) {
	lp := newLinkPage(t, false)
	w := lp.ask("GET", lp.path(), lp.chiToken, "")
	for _, want := range []string{"Accept this copy?", "Accept to add a copy of an artifact to Shared with you. ana (@ana on cadenza.test) will see", `action="` + lp.path() + `/accept"`, "/report?url="} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("the page lacks %q: %s", want, w.Body)
		}
	}
	if strings.Contains(w.Body.String(), "Launch checklist") {
		t.Error("the page has the title before it was accepted")
	}
	if got := lp.ask("POST", lp.path()+"/accept", lp.chiToken, ""); got.Code != http.StatusForbidden {
		t.Errorf("accepted without the form's token: %d", got.Code)
	}
	w = lp.ask("POST", lp.path()+"/accept", lp.chiToken, lp.form(t, lp.chiToken))
	to := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(to, "/s/") || to == lp.path() {
		t.Fatalf("accepted: %d to %q, want the copy's own address", w.Code, to)
	}
	for _, path := range []string{to, lp.path()} {
		if got := lp.ask("GET", path, lp.chiToken, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "Launch checklist") ||
			!strings.Contains(got.Body.String(), to+"/files/") {
			t.Errorf("%s after accepting: %d %s", path, got.Code, got.Body)
		}
	}
	if got := lp.ask("GET", to, lp.baoToken, ""); got.Code != http.StatusNotFound {
		t.Errorf("the copy's own address for somebody who never accepted: %d", got.Code)
	}
}

// The page says as whom accepting shows you, and the form carries that name:
// when it isn't yours any more, nothing is accepted.
func TestALinksPageSaysHowYouWillBeSeen(t *testing.T) {
	lp := newLinkPage(t, false)
	body := lp.ask("GET", lp.path(), lp.chiToken, "").Body.String()
	for _, want := range []string{"ana (@ana on cadenza.test) will see you as @chi.", `<input type="hidden" name="as" value="chi">`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q: %s", want, body)
		}
	}
	csrf := lp.form(t, lp.chiToken)
	lp.as = "chi.before"
	if w := lp.ask("POST", lp.path()+"/accept", lp.chiToken, csrf); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Your @name changed") {
		t.Fatalf("accepted under another name: %d %s", w.Code, w.Body)
	}
	lp.as = "chi"
	if w := lp.ask("POST", lp.path()+"/accept", lp.chiToken, csrf); w.Code != http.StatusSeeOther {
		t.Fatalf("accepted under the name shown: %d %s", w.Code, w.Body)
	}
}

func TestALinkThatLetsNobodyInSaysWhy(t *testing.T) {
	lp := newLinkPage(t, true)
	csrf := lp.form(t, lp.chiToken)
	if w := lp.ask("POST", lp.path()+"/accept", lp.baoToken, csrf); w.Code != http.StatusSeeOther {
		t.Fatalf("the first: %d %s", w.Code, w.Body)
	}
	for method, path := range map[string]string{"GET": lp.path(), "POST": lp.path() + "/accept"} {
		if w := lp.ask(method, path, lp.chiToken, csrf); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "This link was already used") {
			t.Errorf("%s, the second person: %d %s", method, w.Code, w.Body)
		}
	}
	renewed, err := lp.Sharing.RenewPage(context.Background(), lp.ana, lp.copy.ID, lp.copy.Link)
	if err != nil {
		t.Fatal(err)
	}
	if w := lp.ask("GET", lp.path(), lp.chiToken, ""); w.Code != http.StatusNotFound {
		t.Errorf("the old link: %d", w.Code)
	}
	lp.copy = renewed
	if _, err := lp.Sharing.SetPage(context.Background(), lp.ana, renewed.ID, sharing.CopySetInput{On: new(false)}); err != nil {
		t.Fatal(err)
	}
	if w := lp.ask("GET", lp.path(), lp.chiToken, ""); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "no longer active") {
		t.Errorf("a link that is off: %d %s", w.Code, w.Body)
	}
}

// Signed out, a copy's link, a copy sent to a person and an address that
// leads nowhere can't be told apart, to look at or to accept.
func TestALinksPageSignedOutTellsNothing(t *testing.T) {
	lp := newLinkPage(t, false)
	answer := func(method, path, slug string) string {
		w := lp.ask(method, path, "", "a-token")
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: %d", method, path, w.Code)
		}
		return strings.ReplaceAll(w.Body.String(), slug, "SLUG")
	}
	link := strings.TrimPrefix(lp.path(), "/s/")
	want := answer("GET", "/s/nowhere", "nowhere")
	for _, slug := range []string{link, lp.slug} {
		if got := answer("GET", "/s/"+slug, slug); got != want {
			t.Errorf("%s differs from nowhere: %s\n%s", slug, got, want)
		}
	}
	if got := answer("POST", "/s/"+link+"/accept", link); got != answer("POST", "/s/nowhere/accept", "nowhere") {
		t.Errorf("accepting tells the link from nowhere: %s", got)
	}
}
