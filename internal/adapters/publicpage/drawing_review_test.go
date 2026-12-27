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
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A copy of a drawing, opened on its /s/ page by the person it was sent to:
// the page is HTML with the pages' policy, the words of the drawing are text
// and never markup, the vector picture is not put into the page, and every
// file of the drawing can be fetched from the copy.
func TestReviewCopyPageOfADrawing(t *testing.T) {
	e := testkit.New(t)
	ctx := context.Background()
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	bao, baoToken := e.Person(t, "bao")
	photo := e.Upload("photo.png", media.TypePNG, []byte("a photo"))
	scene := `{"type":"excalidraw","elements":[{"id":"t","type":"text","x":0,"y":0,"text":"</script><script>alert(1)</script><img src=x onerror=alert(2)>"},` +
		`{"id":"u","type":"text","x":0,"y":50,"text":"![pixel](https://example.com/pixel.png) [go](javascript:alert(3))"},` +
		`{"id":"i","type":"image","x":0,"y":90,"fileId":"p"}],"files":{"p":{"dataURL":"file:` + photo.SHA256 + `"}}}`
	in := library.DrawingInput{
		File:    e.Upload("map.excalidraw", media.TypeOctetStream, []byte(scene)),
		PNG:     e.Upload("map.png", media.TypePNG, []byte("png of the map")),
		SVG:     e.Upload("map.svg", media.TypeOctetStream, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><text>light</text></svg>`)),
		SVGDark: e.Upload("dark.svg", media.TypeOctetStream, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><text>dark</text></svg>`)),
		Inside:  []media.FileRef{photo}, Box: []float64{0, 0, 100, 100},
	}
	made, err := e.Library.NewDrawing(ctx, ana, library.UploadArtifactInput{Title: "Map"}, in)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := e.Sharing.Send(ctx, ana, made.ArtifactID, sharing.SendInput{To: "@bao"})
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
	checkDrawingPage(t, w, in.PNG.SHA256)
	// Every file of the drawing comes with the copy.
	for name, hash := range map[string]string{"scene": in.File.SHA256, "png": in.PNG.SHA256, "svg": in.SVG.SHA256, "dark svg": in.SVGDark.SHA256, "photo inside": photo.SHA256} {
		if _, err := e.Sharing.SharedFile(ctx, bao, items.Items[0].ID, hash); err != nil {
			t.Errorf("the copy does not give its %s: %v", name, err)
		}
	}
	// And nothing else.
	other := e.Upload("other.png", media.TypePNG, []byte("not in the drawing"))
	if _, err := e.Library.Upload(ctx, ana, library.UploadArtifactInput{Title: "Other", Files: []media.FileRef{other}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sharing.SharedFile(ctx, bao, items.Items[0].ID, other.SHA256); err == nil {
		t.Error("the copy gives a file that is not the drawing's")
	}
}

func checkDrawingPage(t *testing.T, w *httptest.ResponseRecorder, png string) {
	t.Helper()
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("page %d: %.300s", w.Code, body)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("the page is %s", ct)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") && !strings.Contains(csp, "default-src 'self'") || strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "script-src 'unsafe-inline'") {
		t.Errorf("the page's policy: %s", csp)
	}
	for _, bad := range []string{"<script>alert(1)", "<img src=x", "onerror=alert(2)>", `href="javascript:`, `src="https://example.com/pixel.png"`, "<svg xmlns", "image/svg"} {
		if strings.Contains(body, bad) {
			i := strings.Index(body, bad)
			t.Errorf("the page holds %q: …%s…", bad, body[max(0, i-120):min(len(body), i+160)])
		}
	}
	if !strings.Contains(body, png) {
		t.Errorf("the page does not show the drawing's PNG")
	}
}
