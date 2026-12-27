package publicpage

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// door is one server where Ana made a link to her artifact, and its page.
type door struct {
	*testkit.Env
	ana, bao           kernel.OwnerID
	anaToken, baoToken string
	chiToken           string
	artifact           string
	link               sharing.ShareLinkView
	token              string
	pages              http.Handler
}

func newDoor(t *testing.T, in sharing.ShareLinkInput) *door {
	t.Helper()
	d := &door{Env: testkit.New(t)}
	d.ana, d.anaToken = d.Public(t)
	d.Handle(t, d.ana, "ana")
	d.bao, d.baoToken = d.Person(t, "bao")
	_, d.chiToken = d.Person(t, "chi")
	_, actor := d.Session(t, d.Machine(t, "vm"), "session-1")
	file := d.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	out, err := d.Library.Show(t.Context(), actor, library.ShowInput{Title: "Launch checklist", Summary: "x", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	d.artifact = out.ThreadID
	in.SendID = kernel.NewID("press")
	if d.link, err = d.Sharing.MakeShareLink(t.Context(), d.ana, d.artifact, in); err != nil {
		t.Fatal(err)
	}
	_, d.token, _ = strings.Cut(d.link.Address, "/l/")
	d.pages = New(Deps{Sharing: d.Sharing, Access: d.Access, Accounts: d.Accounts, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Cookie: "cadenza_session", AppURL: "https://app.cadenza.test/", PublicURL: "https://cadenza.test"})
	return d
}

func (d *door) call(session, method, path string, form url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://cadenza.test"+path, strings.NewReader(form.Encode()))
	if session != "" {
		r.AddCookie(&http.Cookie{Name: "cadenza_session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"})
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "https://cadenza.test")
	}
	w := httptest.NewRecorder()
	d.pages.ServeHTTP(w, r)
	return w
}

func (d *door) open(session string) (int, string) {
	w := d.call(session, http.MethodGet, "/l/"+d.token, nil, nil)
	return w.Code, w.Body.String()
}

// in reports whether Bao can open the artifact.
func (d *door) in(t *testing.T) bool {
	t.Helper()
	_, err := d.Library.Resolve(t.Context(), library.Caller{Account: d.bao}, d.artifact, librarydomain.RoleView)
	return err == nil
}

// The page at a link says who shares what kind of thing and never its title,
// and opening it lets nobody in: that takes the form.
func TestShareLinkPage(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})
	code, body := d.open("")
	for _, want := range []string{"ana shared an artifact with you", `<p class="meta">@ana on cadenza.test</p>`, "You can edit it. Sign in to accept.", `<a class="go" rel="noreferrer" href="/signin?return=%2Fl%2F` + d.token} {
		if code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("signed out %d, without %q: %s", code, want, body)
		}
	}
	w := d.call(d.baoToken, http.MethodGet, "/l/"+d.token, nil, nil)
	signedIn := w.Body.String()
	if !strings.Contains(signedIn, "You can edit it and view older versions.") {
		t.Error("editors can view older versions, not edit them")
	}
	if !strings.Contains(signedIn, `action="/l/accept"`) || !strings.Contains(signedIn, `value="`+d.token+`"`) {
		t.Errorf("no way to accept: %s", signedIn)
	}
	for who, page := range map[string]string{"signed out": body, "Bao": signedIn} {
		if strings.Contains(page, "Launch checklist") || strings.Contains(page, d.artifact) {
			t.Errorf("%s reads which artifact it is: %s", who, page)
		}
		if !strings.Contains(page, d.link.ID) || strings.Contains(page, "report?url="+url.QueryEscape(d.link.Address)) {
			t.Errorf("%s: the report must name the link's id and not its token: %s", who, page)
		}
	}
	if d.in(t) {
		t.Fatal("opening the page let Bao in")
	}
}

// The page says as whom accepting shows you, and the form carries that name:
// when it isn't yours any more, nobody comes in.
func TestShareLinkPageSaysHowYouWillBeSeen(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleView})
	w := d.call(d.baoToken, http.MethodGet, "/l/"+d.token, nil, nil)
	body := w.Body.String()
	for _, want := range []string{"You can view it, older versions too.", "Everyone with access will see you as @bao.", `<a class="go no" href="https://app.cadenza.test/">Decline</a>`, `<input type="hidden" name="as" value="bao">`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page doesn't say %q: %s", want, body)
		}
	}
	_, csrf, _ := strings.Cut(body, `name="csrf" value="`)
	csrf, _, _ = strings.Cut(csrf, `"`)
	got := d.call(d.baoToken, http.MethodPost, "/l/accept", url.Values{"token": {d.token}, "csrf": {csrf}, "as": {"another"}}, w.Result().Cookies())
	if got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "Your @name changed") || d.in(t) {
		t.Errorf("accepted as another name: %d, Bao is in: %v, %s", got.Code, d.in(t), got.Body)
	}
}

// A session that ends before Accept leads through signing in back to the link.
func TestAcceptSignedOutLeadsThroughSignInAndBack(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleView})
	page := d.call(d.baoToken, http.MethodGet, "/l/"+d.token, nil, nil)
	csrf := csrfField.FindStringSubmatch(page.Body.String())[1]
	w := d.call("", http.MethodPost, "/l/accept", url.Values{"token": {d.token}, "csrf": {csrf}}, page.Result().Cookies())
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), `<a class="go" rel="noreferrer" href="/signin?return=%2Fl%2F`+d.token+`">`) {
		t.Errorf("%d, no way to sign in: %s", w.Code, w.Body)
	}
}

// The old address of a link that was reset says whom to ask, as any wrong one.
func TestAShareLinkThatWasResetSaysWhomToAsk(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleView})
	if _, err := d.Sharing.RenewShareLink(t.Context(), d.ana, d.link.ID, d.link.Address); err != nil {
		t.Fatal(err)
	}
	reset, was := d.open("")
	d.token = "never-was-one"
	if wrong, body := d.open(""); reset != http.StatusNotFound || !strings.Contains(was, "Ask the sender for a new link.") || wrong != reset || body != was {
		t.Errorf("reset: %d %s\nwrong: %d %s", reset, was, wrong, body)
	}
}

// Accept takes the form's own token and the link's token in the form.
func TestShareLinkPageAccept(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})
	w := d.call(d.baoToken, http.MethodGet, "/l/"+d.token, nil, nil)
	signedIn := w.Body.String()
	_, csrf, _ := strings.Cut(signedIn, `name="csrf" value="`)
	csrf, _, _ = strings.Cut(csrf, `"`)
	cookies := w.Result().Cookies()
	form := url.Values{"token": {d.token}, "csrf": {csrf}}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"without its form token": d.call(d.baoToken, http.MethodPost, "/l/accept", url.Values{"token": {d.token}}, cookies),
		"signed out":             d.call("", http.MethodPost, "/l/accept", form, cookies),
		"token in the address":   d.call(d.baoToken, http.MethodPost, "/l/accept?token="+d.token, url.Values{"csrf": {csrf}}, cookies),
	} {
		if w.Code < 400 || d.in(t) {
			t.Errorf("%s: %d, and Bao is in: %v", name, w.Code, d.in(t))
		}
	}
	if w := d.call(d.baoToken, http.MethodPost, "/l/accept", form, cookies); w.Code != http.StatusOK || !d.in(t) ||
		!strings.Contains(w.Body.String(), `href="https://app.cadenza.test/a/`+d.artifact+`"`) {
		t.Fatalf("accept: %d %s", w.Code, w.Body)
	}
	if _, again := d.open(d.baoToken); !strings.Contains(again, "Launch checklist") || strings.Contains(again, "<form") {
		t.Errorf("opened again by who is in: %s", again)
	}
}

// Who can view already is told that a Can edit link changes nothing for them,
// and whom to ask.
func TestShareLinkPageSaysThatTheRoleStays(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})
	view, err := d.Sharing.MakeShareLink(t.Context(), d.ana, d.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-view"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Sharing.AcceptShareLink(t.Context(), d.bao, view.Address, ""); err != nil {
		t.Fatal(err)
	}
	code, body := d.open(d.baoToken)
	for _, want := range []string{"You already have this", "You can view it. Ask ana to change it.", `href="https://app.cadenza.test/a/` + d.artifact + `"`} {
		if code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%d, without %q: %s", code, want, body)
		}
	}
	if strings.Contains(body, "Added to your library") {
		t.Error("nothing was added")
	}
}

func TestShareLinkPageSaysWhyNot(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleView, OnePerson: true})
	if _, body := d.open(d.anaToken); !strings.Contains(body, "This is your own link") {
		t.Errorf("the owner: %s", body)
	}
	if _, err := d.Sharing.AcceptShareLink(t.Context(), d.bao, d.token, ""); err != nil {
		t.Fatal(err)
	}
	for _, session := range []string{"", d.chiToken} {
		if code, body := d.open(session); code != http.StatusConflict || !strings.Contains(body, "This link was already used") {
			t.Errorf("used, %q: %d %s", session, code, body)
		}
	}
	off := false
	if _, err := d.Sharing.SetShareLink(t.Context(), d.ana, d.link.ID, sharing.ShareLinkSet{On: &off}); err != nil {
		t.Fatal(err)
	}
	if code, body := d.open(d.chiToken); code != http.StatusForbidden || !strings.Contains(body, "no longer active") {
		t.Errorf("off: %d %s", code, body)
	}
	if err := d.Sharing.DeleteShareLink(t.Context(), d.ana, d.link.ID); err != nil {
		t.Fatal(err)
	}
	code, body := d.open(d.chiToken)
	nowhere := d.call(d.chiToken, http.MethodGet, "/l/nowhere", nil, nil)
	if code != http.StatusNotFound || nowhere.Code != code || nowhere.Body.String() != body {
		t.Errorf("deleted %d %s\nnowhere %d %s", code, body, nowhere.Code, nowhere.Body)
	}
}

// The line a server logs about each request holds no token of a link.
func TestShareLinkTokenIsNotLogged(t *testing.T) {
	d := newDoor(t, sharing.ShareLinkInput{Role: librarydomain.RoleView})
	var logs bytes.Buffer
	mux := http.NewServeMux()
	mux.Handle("/l/", d.pages)
	h := observe.Handler(mux, slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})), observe.NewRequests())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "https://cadenza.test/l/"+d.token, nil))
	if logs.Len() == 0 || strings.Contains(logs.String(), d.token) {
		t.Errorf("the log: %s", logs.String())
	}
}
