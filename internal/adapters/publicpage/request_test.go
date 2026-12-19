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

// A copy waiting for its person to accept says so on its /s/ page: who
// sent it and what kind of thing, never the title, with a link to answer
// in the app (R60). Once accepted, the page shows the copy; to anyone else
// it is still missing.
func TestPersonPageOfAShareRequest(t *testing.T) {
	e := testkit.New(t)
	ctx := context.Background()
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	bao, baoToken := e.Person(t, "bao")
	_, chiToken := e.Person(t, "chi")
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
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Cookie: "cadenza_session", AppURL: "https://app.cadenza.test/"})
	open := func(token string) (int, string) {
		r := httptest.NewRequest("GET", "https://cadenza.test/s/"+slug, nil)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "cadenza_session", Value: token})
		}
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}

	code, body := open(baoToken)
	if code != http.StatusOK || !strings.Contains(body, "Waiting for you to accept") ||
		!strings.Contains(body, "ana (@ana on cadenza.test) wants to share a post with you") ||
		!strings.Contains(body, `href="https://app.cadenza.test/shared"`) || strings.Contains(body, "Launch checklist") {
		t.Fatalf("the request page %d: %s", code, body)
	}
	if code, body := open(chiToken); code != http.StatusNotFound || !strings.Contains(body, "Nothing here") {
		t.Fatalf("someone else %d: %s", code, body)
	}
	if code, _ := open(""); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}

	items, err := e.Sharing.Shared(ctx, bao, "")
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("shared %+v %v", items, err)
	}
	if _, err := e.Sharing.Decide(ctx, bao, items.Items[0].ID, sharingdomain.ShareAcceptOnce); err != nil {
		t.Fatal(err)
	}
	if code, body := open(baoToken); code != http.StatusOK || !strings.Contains(body, "Launch checklist") {
		t.Fatalf("after accepting %d: %s", code, body)
	}
}

func TestSenderAndArticle(t *testing.T) {
	for p, want := range map[sharing.Person]string{
		{Handle: "mai", Name: "Mai Tran", Server: "x.test"}: "Mai Tran (@mai on x.test)",
		{Handle: "mai", Server: "x.test"}:                   "@mai on x.test",
		{Name: "Mai", Server: "x.test"}:                     "Mai on x.test",
		{Server: "x.test"}:                                  "Someone on x.test",
	} {
		if got := sender(p); got != want {
			t.Errorf("%+v: %q, want %q", p, got, want)
		}
	}
	for kind, want := range map[string]string{"post": "a post", "upload": "an upload", "": "something"} {
		if got := article(kind); got != want {
			t.Errorf("%q: %q, want %q", kind, got, want)
		}
	}
}
