package httpapi_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const drawingScene = `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Hà Nội"}]}`

func (w *together) agentDrawing(t *testing.T) string {
	f := w.UploadAs(t, w.agent, "map.excalidraw", media.TypeOctetStream, []byte(drawingScene))
	out, err := w.Library.Show(t.Context(), w.agent, library.ShowInput{Title: "Map", NewThread: true, RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{{File: &f}}})
	w.must(t, err)
	return out.ThreadID
}

func (w *together) drawingBody(t *testing.T, name, token string) string {
	if token == "" || token == w.agentKey {
		return "{}"
	}
	put := func(n, typ, b string) media.FileRef {
		f := media.FileRef{Name: n, Type: typ, Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(b)))}
		w.upload(t, token, f, []byte(b))
		return f
	}
	v := spec.DrawingViews{PNG: put("map.png", media.TypePNG, "picture"), SVG: put("map.svg", media.TypeOctetStream, "<svg/>"), SVGDark: put("dark.svg", media.TypeOctetStream, "<svg><g/></svg>"), Box: []float64{0, 0, 20, 20}}
	var in any = spec.DrawingPicturesInput{DrawingViews: v, Version: 1}
	if name != "drawing-pictures" {
		d := spec.DrawingInput{DrawingViews: v, File: put("map.excalidraw", media.TypeOctetStream, strings.ReplaceAll(drawingScene, "Hà Nội", "Huế"))}
		in = spec.DrawingSaveInput{DrawingInput: d, BaseVersion: 1}
		if name == "drawing-new" {
			in = spec.DrawingNewInput{DrawingInput: d, Title: "Cities"}
		}
	}
	b, err := json.Marshal(in)
	w.must(t, err)
	return string(b)
}

func TestDrawingCalls(t *testing.T) {
	w := newTogether(t)
	for _, token := range []string{w.anaToken, w.maiToken, w.agentKey, ""} {
		got := w.answerTo(t, "POST", "/api/v1/artifacts/drawings", token, w.drawingBody(t, "drawing-new", token))
		if strings.HasPrefix(got, "201") != (token == w.anaToken || token == w.maiToken) {
			t.Errorf("new: %s", got)
		}
	}
	id := w.agentDrawing(t)
	path := "/api/v1/artifacts/" + id
	for _, token := range []string{w.anaToken, w.maiToken, "", w.agentKey} {
		got := w.answerTo(t, "POST", path+"/draw", token, `{"base_version":1,"set":[{"id":"a","text":"New"}]}`)
		if strings.HasPrefix(got, "200") != (token == w.agentKey) {
			t.Errorf("draw: %s", got)
		}
	}
	body := w.drawingBody(t, "drawing-pictures", w.anaToken)
	for i := 0; i < 2; i++ {
		got := w.answerTo(t, "POST", path+"/drawing/pictures", w.anaToken, body)
		if strings.HasPrefix(got, "20") != (i == 0) {
			t.Errorf("pictures %d: %s", i, got)
		}
	}
	posts, err := w.Store.Library().ListPosts(t.Context(), w.ana, id)
	w.must(t, err)
	if len(posts) != 2 || posts[1].Summary != "New" || len(posts[0].Attachments) != 2 {
		t.Fatalf("wrong versions: %+v", posts)
	}
	if posts[0].Attachments[1].File.Drawing.Shapes != 1 {
		t.Error("missing shape count on added pictures")
	}
}

func TestDrawingInOldApp(t *testing.T) {
	w := newTogether(t)
	id := w.agentDrawing(t)
	for _, path := range []string{"/api/v1/library", "/api/v1/threads/" + id} {
		got := w.answerTo(t, "GET", path, w.anaToken, "")
		if !strings.Contains(got, `"kind":"upload"`) {
			t.Errorf("old app needs upload: %.250s", got)
		}
	}
}

func TestDrawingRefusalKeepsNothing(t *testing.T) {
	w := newTogether(t)
	var in spec.DrawingNewInput
	w.must(t, json.Unmarshal([]byte(w.drawingBody(t, "drawing-new", w.anaToken)), &in))
	bad := func(n, typ, s string) media.FileRef {
		f := media.FileRef{Name: n, Type: typ, Size: int64(len(s)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(s)))}
		w.upload(t, w.anaToken, f, []byte(s))
		return f
	}
	for _, change := range []func(*spec.DrawingNewInput){func(i *spec.DrawingNewInput) { i.SVGDark = bad("d.svg", media.TypeOctetStream, "<svg><script/></svg>") }, func(i *spec.DrawingNewInput) { i.File = bad("map.excalidraw", media.TypeOctetStream, "{}") }, func(i *spec.DrawingNewInput) { i.Box = nil }, func(i *spec.DrawingNewInput) { i.PNG.Width = 2561 }, func(i *spec.DrawingNewInput) { i.PNG.Type = media.TypeHTML }, func(i *spec.DrawingNewInput) { i.Inside = []media.FileRef{i.File} }} {
		test := in
		change(&test)
		if code, _ := w.call(t, "POST", "/api/v1/artifacts/drawings", w.anaToken, test, nil); code != 400 {
			t.Errorf("bad file: %d", code)
		}
	}
	if _, err := w.Store.Files().GetFile(t.Context(), w.ana, in.PNG.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("refused save kept a file: %v", err)
	}
}

func TestDrawingInsideSharedNote(t *testing.T) {
	w := newTogether(t)
	id, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.place(t, w.ana, id, w.mai, "edit", "in")
	var d spec.DrawingSaveInput
	w.must(t, json.Unmarshal([]byte(w.drawingBody(t, "drawing-save", w.maiToken)), &d))
	in := spec.NoteSaveInput{BaseVersion: 1, Body: "![Map](map.excalidraw)", Files: []media.FileRef{d.File}}
	b, err := json.Marshal(in)
	w.must(t, err)
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+id+"/note", w.maiToken, string(b)); !strings.HasPrefix(got, "200") {
		t.Fatal(got)
	}
}

func TestDrawingAgentRefusalKeepsNothing(t *testing.T) {
	w := newTogether(t)
	f := w.UploadAs(t, w.agent, "bad.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"type":"iframe"}]}`))
	_, err := w.Library.Show(t.Context(), w.agent, library.ShowInput{Title: "Map", NewThread: true, RetryID: "refused", Attachments: []library.AttachmentInput{{File: &f}}})
	if err == nil {
		t.Fatal("accepted a bad scene")
	}
	if _, err = w.Store.Files().GetFile(t.Context(), w.ana, f.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Error("refused agent scene was recorded")
	}
}

func TestDrawingPicturesAndInsideAreReadable(t *testing.T) {
	w := newTogether(t)
	var in spec.DrawingNewInput
	w.must(t, json.Unmarshal([]byte(w.drawingBody(t, "drawing-new", w.anaToken)), &in))
	photo := media.FileRef{Name: "photo.png", SHA256: sha("photo"), Size: 5, Type: media.TypePNG}
	w.upload(t, w.anaToken, photo, []byte("photo"))
	in.Inside = []media.FileRef{photo}
	b := fmt.Sprintf(`{"type":"excalidraw","elements":[{"id":"i","type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:%s"}}}`, photo.SHA256)
	in.File.SHA256 = sha(b)
	in.File.Size = int64(len(b))
	w.upload(t, w.anaToken, in.File, []byte(b))
	var v spec.PublishOutput
	w.mustCall(t, "POST", "/api/v1/artifacts/drawings", w.anaToken, in, &v)
	w.place(t, w.ana, v.ArtifactID, w.mai, spec.RoleView, "in")
	for _, f := range []media.FileRef{in.File, in.PNG, in.SVG, in.SVGDark, photo} {
		got := w.answerTo(t, "GET", "/api/v1/artifacts/"+v.ArtifactID+"/files/"+f.SHA256, w.maiToken, "")
		if !strings.HasPrefix(got, "200") {
			t.Errorf("read %s: %s", f.Name, got)
		}
	}
}

func TestDrawingRetryAlsoChecksPictures(t *testing.T) {
	w := newTogether(t)
	var in spec.DrawingNewInput
	w.must(t, json.Unmarshal([]byte(w.drawingBody(t, "drawing-new", w.anaToken)), &in))
	var v spec.PublishOutput
	w.mustCall(t, "POST", "/api/v1/artifacts/drawings", w.anaToken, in, &v)
	bad := "<svg><a/></svg>"
	in.SVG.SHA256, in.SVG.Size = sha(bad), int64(len(bad))
	w.upload(t, w.anaToken, in.SVG, []byte(bad))
	if code, _ := w.call(t, "POST", "/api/v1/artifacts/"+v.ArtifactID+"/drawing", w.anaToken, spec.DrawingSaveInput{DrawingInput: in.DrawingInput, BaseVersion: 1}, nil); code != 400 {
		t.Errorf("invalid picture on retry: %d", code)
	}
}
