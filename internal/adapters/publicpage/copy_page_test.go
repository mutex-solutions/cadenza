package publicpage

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// reportData is a data-report post whose finding tries to end the page's
// data script and run its own.
const reportData = `{"headline":[{"label":"Weekly signups","value":1240,"before":980,"unit":"users","good":"up"}],` +
	`"chart":{"mark":"bar","data":{"values":[{"week":"W1","signups":980},{"week":"W2","signups":1240}]},` +
	`"encoding":{"x":{"field":"week"},"y":{"field":"signups","type":"quantitative"}}},` +
	`"table":{"columns":["Region","Signups"],"rows":[["EU",610],["US",630]]},` +
	`"findings":["Mobile drove **most** growth </script><script>alert(1)</script>"],"method":"Product analytics, 2 weeks."}`

// templateCopyPage opens the /s/ page of a data-report post Ana sent Bao,
// as Bao, and returns it with its slug.
func templateCopyPage(t *testing.T) (*httptest.ResponseRecorder, string) {
	t.Helper()
	return copyPage(t, reportData)
}

// copyPage is that page for a data-report post with the given data.
func copyPage(t *testing.T, data string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	e := testkit.New(t)
	ctx := context.Background()
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	bao, baoToken := e.Person(t, "bao")
	_, actor := e.Session(t, e.Machine(t, "vm"), "session-1")
	out, err := e.Library.Show(ctx, actor, library.ShowInput{Title: "Signups report", Summary: "x", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{Template: "data-report", Data: json.RawMessage(data)}}})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := e.Sharing.Send(ctx, ana, out.ThreadID, sharing.SendInput{To: "@bao"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := e.Sharing.Shared(ctx, bao, "")
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("shared %+v %v", items, err)
	}
	if _, err := e.Sharing.Decide(ctx, bao, items.Items[0].ID, sharingdomain.ShareAcceptOnce); err != nil {
		t.Fatal(err)
	}
	_, slug, _ := strings.Cut(sent.Link, "/s/")
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Cookie: "cadenza_session", FileOrigins: []string{"https://files.cadenza.test"}})
	r := httptest.NewRequest("GET", "https://cadenza.test/s/"+slug, nil)
	r.AddCookie(&http.Cookie{Name: "cadenza_session", Value: baoToken, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w := httptest.NewRecorder()
	pages.ServeHTTP(w, r)
	return w, slug
}

// A copy's /s/ page draws a template post: its values without script, the
// same attachments as JSON for the viewer script, and a policy that runs
// only this server's scripts.
func TestCopyPageDrawsTemplatePosts(t *testing.T) {
	w, slug := templateCopyPage(t)
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("page %d: %s", w.Code, body)
	}
	for _, want := range []string{
		`<span class="value">1240</span>`, "was 980", "<td>EU</td>", "<td>630</td>", "<th>signups</th>", "Mobile drove",
		`<div id="cz-view" data-base="/s/` + slug + `" data-copy="c_`, `<script src="/viewer/viewer-page.js" defer></script>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q in %s", want, body)
		}
	}
	if strings.Contains(body, "block: metrics") || strings.Contains(body, "md: ") {
		t.Errorf("page still dumps fields: %s", body)
	}
	// Only the page's own two script elements; the finding's never runs.
	if n := strings.Count(body, "<script"); n != 2 || strings.Contains(body, "<script>alert") {
		t.Errorf("%d script elements: %s", n, body)
	}
	m := regexp.MustCompile(`(?s)<script type="application/json" id="cz-post">(.*?)</script>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no post data: %s", body)
	}
	var post []library.AttachmentView
	if err := json.Unmarshal([]byte(m[1]), &post); err != nil || len(post) != 1 || !strings.Contains(string(post[0].Data), `"block":"metrics"`) {
		t.Fatalf("post data %v: %s", err, m[1])
	}
}

// The page's policy runs only this server's scripts and loads files only
// from where they are served.
func TestCopyPagePolicy(t *testing.T) {
	w, _ := templateCopyPage(t)
	csp := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self' " + webapp.PageLinksHash + ";", "img-src 'self' data: blob: https://files.cadenza.test",
		"frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("policy %q lacks %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("policy %q", csp)
	}
}

// Your own canvas says who it is from on the page of the person you sent it
// to: "owner" would read as them.
func TestCopyPageNamesTheSenderOfTheirOwnWork(t *testing.T) {
	e := testkit.New(t)
	ctx := context.Background()
	ana, anaToken := e.Public(t)
	e.Handle(t, ana, "ana")
	d, err := e.Library.SaveDraft(ctx, ana, library.DraftInput{Title: "Offsite", Body: "Bring a coat."})
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.Library.PublishDraft(ctx, ana, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	e.Person(t, "bao")
	sent, err := e.Sharing.Send(ctx, ana, out.ArtifactID, sharing.SendInput{To: "@bao"})
	if err != nil {
		t.Fatal(err)
	}
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session"})
	_, slug, _ := strings.Cut(sent.Link, "/s/")
	r := httptest.NewRequest("GET", "https://cadenza.test/s/"+slug, nil)
	r.AddCookie(&http.Cookie{Name: "cadenza_session", Value: anaToken, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w := httptest.NewRecorder()
	pages.ServeHTTP(w, r)
	if body := w.Body.String(); w.Code != http.StatusOK || !strings.Contains(body, `<p class="by">ana (@ana on `) {
		t.Fatalf("page %d %s", w.Code, body)
	}
}

// A public page names nobody: not the owner, and not the agent that made the
// version.
func TestPublicPageNamesNobody(t *testing.T) {
	e := testkit.New(t)
	ctx := context.Background()
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	_, agent := e.Session(t, e.Machine(t, "vm"), "s1")
	f := e.UploadAs(t, agent, "a.bin", "application/octet-stream", []byte("x"))
	show, err := e.Library.Show(ctx, agent, library.ShowInput{Title: "Offsite", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &f}}})
	if err != nil {
		t.Fatal(err)
	}
	h, err := e.Sharing.PublishHere(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sharing.SetHost(ctx, ana, h.ID, sharing.ShareHostSettings{AgentsMayPublish: new(true)}); err != nil {
		t.Fatal(err)
	}
	out, err := e.Sharing.AgentShare(ctx, agent, show.ThreadID, sharing.AgentShareInput{To: h.ID})
	if err != nil {
		t.Fatal(err)
	}
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session"})
	_, slug, _ := strings.Cut(out.Link, "/p/")
	w := httptest.NewRecorder()
	pages.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/p/"+slug, nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Offsite") {
		t.Fatalf("page %d %s", w.Code, body)
	}
	for _, name := range []string{"Claude", `class="by"`, "@ana"} {
		if strings.Contains(body, name) {
			t.Errorf("the page says %q", name)
		}
	}
}

// The page holds what a reader sees and no more: each text once, as it
// was rendered, without the Markdown it was made from.
func TestCopyPageSourceHoldsNoMarkdownSource(t *testing.T) {
	w, _ := templateCopyPage(t)
	body := w.Body.String()
	m := regexp.MustCompile(`(?s)<script type="application/json" id="cz-post">(.*?)</script>`).FindStringSubmatch(body)
	if w.Code != http.StatusOK || m == nil {
		t.Fatalf("page %d: %s", w.Code, body)
	}
	if strings.Contains(m[1], `"md"`) || !strings.Contains(m[1], `"html"`) {
		t.Errorf("post data: %s", m[1])
	}
	// Drawn without script once, and once in the data for the viewer.
	if n := strings.Count(body, "Product analytics, 2 weeks."); n != 2 {
		t.Errorf("the method is in the page %d times: %s", n, body)
	}
}
