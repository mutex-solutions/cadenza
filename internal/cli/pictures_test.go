package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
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
	post := w.mustRun("post", "--title", "Sharp", "--template", "ui-change", "--data", `{"summary":"x","after":{"file":"after.png","alt":"The total above one form"}}`, "wide.png")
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
	if !strings.Contains(slot, `"image/png"`) || !strings.Contains(slot, "after.png") || !strings.Contains(slot, `"alt":"The total above one form"`) {
		t.Errorf("template picture: %s", slot)
	}
	if file == nil || file.Type != media.TypePNG || file.Name != "wide.png" || file.PreviewSHA256 == "" {
		t.Errorf("file: %+v", file)
	}
	if !strings.Contains(slot, `"width":40,"height":30`) || file.Width != 3000 || file.Height != 40 {
		t.Errorf("sizes: slot %s, file %dx%d", slot, file.Width, file.Height)
	}
}

// A server from before pictures said their size refuses a template's data
// that does, so it gets the reference it knows.
func TestTemplatePicturesSayTheirSizeOnlyWhereItIsKnown(t *testing.T) {
	files := map[string]prepared{"a.png": {path: "a.png", Prepared: &prepare.Prepared{File: media.FileRef{SHA256: "ab", Width: 40, Height: 30}}}}
	for _, features := range [][]string{nil, {spec.FeaturePictures}, spec.ServerFeatures()} {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Server: "1", API: 1, Features: features})
		refs, err := picturesClient(t, f).slotRefs(context.Background(), []string{"a.png"}, files)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if len(features) > 1 {
			want = 40
		}
		if refs["a.png"].Width != want || refs["a.png"].SHA256 != "ab" {
			t.Errorf("features %v: %+v", features, refs["a.png"])
		}
	}
	// A server that can't say what it knows is not guessed about: the post is tried again.
	f := newFakeAPI(t)
	f.handle("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if refs, err := picturesClient(t, f).slotRefs(context.Background(), []string{"a.png"}, files); err == nil {
		t.Errorf("no answer: %+v", refs)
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

// A picture's description reaches a server that knows it. One from before
// would refuse the whole post: it gets the post without, and the agent is told.
func TestAPicturesDescriptionGoesOnlyWhereItIsKnown(t *testing.T) {
	def, _ := template.Builtin("ui-change")
	data := json.RawMessage(`{"after":{"alt":"The total above one form","file":"after.png"},"summary":"x"}`)
	for _, features := range [][]string{{spec.FeaturePictureSizes}, spec.ServerFeatures()} {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Server: "1", API: 1, Features: features})
		out, warnings, err := picturesClient(t, f).knownAlt(context.Background(), def, data, nil)
		if err != nil {
			t.Fatal(err)
		}
		known := len(features) > 1
		if strings.Contains(string(out), "The total above one form") != known || (len(warnings) == 0) != known {
			t.Errorf("known %v: %s, %v", known, out, warnings)
		}
	}
}

// The post itself leaves the description out for a server from before it.
func TestAPostWithADescriptionReachesAnOldServer(t *testing.T) {
	shot := filepath.Join(t.TempDir(), "after.png")
	if err := os.WriteFile(shot, pngBytes(t, 40, 30), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, features := range [][]string{{spec.FeaturePictureSizes}, spec.ServerFeatures()} {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Server: "1", API: 1, Features: features})
		f.answer("POST /api/v1/uploads", spec.UploadResponse{})
		f.answer("POST /api/v1/posts", spec.ShowOutput{PostID: "p_1", ThreadID: "t_1"})
		data, _ := json.Marshal(map[string]any{"summary": "x", "after": map[string]string{"file": shot, "alt": "The total above one form"}})
		r := f.run("", "post", "--new", "--title", "T", "--template", "ui-change", "--data", string(data))
		if r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.errOut.String())
		}
		var in spec.ShowInput
		f.body("POST /api/v1/posts", &in)
		known := len(features) > 1
		if sent := string(in.Attachments[0].Data); strings.Contains(sent, `"alt"`) != known {
			t.Errorf("known %v: %s", known, sent)
		}
		if told := strings.Contains(r.out.String(), "left out"); told == known {
			t.Errorf("known %v, the agent is told %v: %s", known, told, r.out.String())
		}
	}
}
