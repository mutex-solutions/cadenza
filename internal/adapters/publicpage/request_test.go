package publicpage

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// requestPage is one server where Ana sent Bao a copy that waits for his
// answer, and its /s/ page opened with a session token ("" signed out).
type requestPage struct {
	*testkit.Env
	bao                kernel.OwnerID
	anaToken           string
	baoToken, chiToken string
	slug               string
	open               func(token string) (int, string)
	// openAt is open for another address under /s/.
	openAt func(slug, token string) (int, string)
}

func newRequestPage(t *testing.T) *requestPage {
	t.Helper()
	return newRequestPageOver(t, false)
}

// newRequestPageOver is newRequestPage on a server whose cookies are Secure
// (HTTPS) when secure: the browser then holds __Host-cadenza_session.
func newRequestPageOver(t *testing.T, secure bool) *requestPage {
	t.Helper()
	e := testkit.New(t)
	ctx := context.Background()
	ana, anaToken := e.Public(t)
	e.Handle(t, ana, "ana")
	rp := &requestPage{Env: e, anaToken: anaToken}
	rp.bao, rp.baoToken = e.Person(t, "bao")
	_, rp.chiToken = e.Person(t, "chi")
	_, actor := e.Session(t, e.Machine(t, "vm"), "session-1")
	file := e.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	out, err := e.Library.Show(ctx, actor, library.ShowInput{Title: "Launch checklist", Summary: "x", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := e.Sharing.Send(ctx, ana, out.ThreadID, sharing.SendInput{To: "@bao"})
	if err != nil {
		t.Fatal(err)
	}
	_, slug, _ := strings.Cut(sent.Link, "/s/")
	rp.slug = slug
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Cookie: "cadenza_session", AppURL: "https://app.cadenza.test/", SecureCookies: secure})
	name := "cadenza_session"
	if secure {
		name = "__Host-cadenza_session"
	}
	rp.open = func(token string) (int, string) { return rp.openAt(slug, token) }
	rp.openAt = func(slug, token string) (int, string) {
		r := httptest.NewRequest("GET", "https://cadenza.test/s/"+slug, nil)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: name, Value: token, Secure: true, HttpOnly: true,
				SameSite: http.SameSiteLaxMode, Path: "/"})
		}
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	return rp
}

// A copy waiting for its person to accept says so on its /s/ page: who
// sent it and what kind of thing, never the title, with a link to answer
// in the app. To anyone else it is still missing.
func TestPersonPageOfAShareRequest(t *testing.T) {
	rp := newRequestPage(t)
	code, body := rp.open(rp.baoToken)
	for _, want := range []string{"Share request", "ana (@ana on cadenza.test) wants to share an artifact with you",
		`href="https://app.cadenza.test/shared"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the request page lacks %q", want)
		}
	}
	if code != http.StatusOK || strings.Contains(body, "Launch checklist") {
		t.Fatalf("the request page %d: %s", code, body)
	}
	if code, body := rp.open(rp.chiToken); code != http.StatusNotFound || !strings.Contains(body, "Nothing here") {
		t.Fatalf("someone else %d: %s", code, body)
	}
	if code, body := rp.open(""); code != http.StatusUnauthorized || !strings.Contains(body, `href="/signin?return=%2Fs%2F`) {
		t.Fatalf("signed out %d, without a way to sign in: %s", code, body)
	}
}

// Once accepted, the same link shows the copy.
func TestPersonPageAfterAccepting(t *testing.T) {
	rp := newRequestPage(t)
	ctx := context.Background()
	items, err := rp.Sharing.Shared(ctx, rp.bao, "")
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("shared %+v %v", items, err)
	}
	if _, err := rp.Sharing.Decide(ctx, rp.bao, items.Items[0].ID, sharingdomain.ShareAcceptOnce); err != nil {
		t.Fatal(err)
	}
	if code, body := rp.open(rp.baoToken); code != http.StatusOK || !strings.Contains(body, "Launch checklist") {
		t.Fatalf("after accepting %d: %s", code, body)
	}
}

// Signed out, the page of a copy sent to a person and an address that leads
// nowhere can't be told apart.
func TestPersonPageSignedOutTellsNothing(t *testing.T) {
	rp := newRequestPage(t)
	nowhere := kernel.NewID("")
	code, body := rp.open("")
	otherCode, otherBody := rp.openAt(nowhere, "")
	if code != http.StatusUnauthorized || otherCode != code || strings.ReplaceAll(otherBody, nowhere, rp.slug) != body {
		t.Fatalf("a copy: %d %s\nnowhere: %d %s", code, body, otherCode, otherBody)
	}
	if !strings.Contains(body, `Sign in to continue`) || !strings.Contains(body, `Use your account on this server.`) || !strings.Contains(body, `class="go" rel="noreferrer" href="/signin?return=%2Fs%2F`) {
		t.Error("signed-out copy needs a clear sign-in button")
	}
	if code, _ := rp.openAt(nowhere, rp.chiToken); code != http.StatusNotFound {
		t.Fatalf("nowhere, signed in: %d", code)
	}
}

func TestSenderAndArticle(t *testing.T) {
	for p, want := range map[sharing.Person]string{
		{Handle: "mai", Name: "Mai Tran", Server: "x.test"}: "Mai Tran (@mai on x.test)",
		{Handle: "mai", Server: "x.test"}:                   "@mai on x.test",
		{Name: "Mai", Server: "x.test"}:                     "Mai on x.test",
		{Server: "x.test"}:                                  "Someone on x.test",
		{Name: "Someone on x.test", Server: "x.test"}:       "Someone on x.test",
	} {
		if got := sender(p); got != want {
			t.Errorf("%+v: %q, want %q", p, got, want)
		}
	}
	for kind, want := range map[string]string{"post": "an artifact", "upload": "an upload", "": "an artifact"} {
		if got := article(kind); got != want {
			t.Errorf("%q: %q, want %q", kind, got, want)
		}
	}
}

// Over HTTPS the session cookie is __Host-cadenza_session, as the API sets
// it: the /s/ page reads that name, and never the unprefixed one.
func TestPersonPageOverHTTPS(t *testing.T) {
	rp := newRequestPageOver(t, true)
	if code, body := rp.open(rp.baoToken); code != http.StatusOK || !strings.Contains(body, "Share request") {
		t.Fatalf("signed in over HTTPS: %d %s", code, body)
	}
	if code, _ := rp.open(""); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}
}

// The person a copy was sent to can report it from its page, once accepted;
// or take it out of their library; the sender sees no such links on their own copy.
func TestAcceptedCopyPageLinksToReportAndRemove(t *testing.T) {
	rp := newRequestPage(t)
	const link = "https://app.cadenza.test/shared?report="
	if _, body := rp.open(rp.baoToken); strings.Contains(body, link) {
		t.Fatalf("a waiting request offers Report: %s", body)
	}
	items, err := rp.Sharing.Shared(context.Background(), rp.bao, "")
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("shared %+v %v", items, err)
	}
	id := items.Items[0].ID
	if _, err := rp.Sharing.Decide(context.Background(), rp.bao, id, sharingdomain.ShareAcceptOnce); err != nil {
		t.Fatal(err)
	}
	if code, body := rp.open(rp.baoToken); code != 200 || !strings.Contains(body, `<a href="`+link+id+`&amp;version=1" rel="nofollow">Report this page</a>`) {
		t.Fatalf("the accepted copy's page %d lacks Report: %s", code, body)
	}
	in := `<p class="meta"><a href="https://app.cadenza.test/">In your library</a></p>`
	if _, body := rp.open(rp.baoToken); !strings.Contains(body, in) {
		t.Errorf("the accepted copy's page doesn't lead to the library: %s", body)
	}
	if _, body := rp.open(rp.anaToken); strings.Contains(body, "In your library") {
		t.Errorf("the sender's own view says it is in their library: %s", body)
	}
	if _, body := rp.open(rp.baoToken); !strings.Contains(body, `<a href="https://app.cadenza.test/shared?remove=`+id+`" rel="nofollow">Remove from my library</a>`) {
		t.Fatalf("the accepted copy's page lacks Remove from my library: %s", body)
	}
	if code, body := rp.open(rp.anaToken); code != 200 || strings.Contains(body, "app.cadenza.test/shared?") {
		t.Fatalf("the sender's page %d: %s", code, body)
	}
}

// The page of a copy somebody accepted names its sender as they knew them when
// the sender blocked them, whatever the sender is called since.
func TestPersonPageNamesASenderWhoBlockedAsBefore(t *testing.T) {
	rp := newRequestPage(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	items, err := rp.Sharing.Shared(ctx, rp.bao, "")
	must(err)
	_, err = rp.Sharing.Decide(ctx, rp.bao, items.Items[0].ID, sharingdomain.ShareAcceptOnce)
	must(err)
	ana := kernel.OwnerID(items.Items[0].From.ID)
	must(rp.Sharing.Block(ctx, ana, string(rp.bao), true))
	name, handle := "Quiet Person", "quiet.place"
	_, err = rp.Sharing.SetPeople(ctx, ana, sharing.PeopleInput{Name: &name, Handle: &handle})
	must(err)
	for who, c := range map[string]struct{ token, by string }{
		"who was blocked": {rp.baoToken, "ana (@ana on "}, "the sender": {rp.anaToken, "Quiet Person (@quiet.place on "},
	} {
		if code, body := rp.open(c.token); code != http.StatusOK || !strings.Contains(body, `<p class="by">`+c.by) {
			t.Errorf("%s: page %d %s, want by %q", who, code, body, c.by)
		}
	}
}
