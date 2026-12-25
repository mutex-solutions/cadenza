package cli

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// An account that keeps pictures sharp gets PNG from its agents, as a file
// and in a template's picture slot, with the size it had.
func TestPostKeepsPicturesSharpWhenTheAccountSaysSo(t *testing.T) {
	w := newWorld(t)
	w.login()
	if err := w.Files.SetKeepSharp(context.Background(), w.owner, true); err != nil {
		t.Fatal(err)
	}
	w.writeFile("wide.png", pngBytes(t, 3000, 40))
	w.writeFile("after.png", pngBytes(t, 40, 30))
	post := w.mustRun("post", "--title", "Sharp", "--template", "ui-change", "--data", `{"summary":"x","after":{"file":"after.png"}}`, "wide.png")
	v, err := w.Library.ThreadView(context.Background(), w.owner, post["thread"].(string))
	if err != nil {
		t.Fatal(err)
	}
	var slot string
	var file *media.FileRef
	for _, a := range v.Posts[0].Attachments {
		if a.File != nil {
			file = a.File
		} else {
			slot = string(a.Data)
		}
	}
	if !strings.Contains(slot, `"image/png"`) || !strings.Contains(slot, "after.png") {
		t.Errorf("template picture: %s", slot)
	}
	if file == nil || file.Type != media.TypePNG || file.Name != "wide.png" || file.PreviewSHA256 == "" {
		t.Errorf("file: %+v", file)
	}
}

// picturesClient is a session of a scripted server.
func picturesClient(t *testing.T, f *fakeAPI) *client {
	t.Helper()
	w := newWorld(t)
	return &client{a: w.app(w.stderr), server: f.srv.URL, sessionKey: "k"}
}

// A server from before the choice has no such call: pictures are made
// smaller, and it is asked once for a post with many pictures.
func TestAnOldServerGetsSmallerPictures(t *testing.T) {
	f := newFakeAPI(t)
	ask := picturesClient(t, f).keepSharp()
	for range 3 {
		if sharp, err := ask(context.Background()); err != nil || sharp {
			t.Fatalf("sharp %v, %v", sharp, err)
		}
	}
	if n := f.called("GET /api/v1/pictures"); n != 1 {
		t.Fatalf("asked %d times", n)
	}
}

// A server that can't say now is not taken for one that wants them smaller.
func TestAFailedAnswerIsNotSmaller(t *testing.T) {
	f := newFakeAPI(t)
	f.refuse("GET /api/v1/pictures", http.StatusServiceUnavailable, "unavailable", "busy", "")
	if _, err := picturesClient(t, f).keepSharp()(context.Background()); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("got %v", err)
	}
}
