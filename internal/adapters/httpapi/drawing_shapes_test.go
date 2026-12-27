package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The editor can't open a line without points, and then not the rest either.
const shutScene = `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Quay"},{"id":"l1","type":"line","x":0}]}`

func namesTheShape(t *testing.T, way, got string) {
	t.Helper()
	if !strings.HasPrefix(got, "400") || !strings.Contains(got, `shape \"l1\" (line)`) || !strings.Contains(got, "points") {
		t.Errorf("%s: %.200s", way, got)
	}
}

func TestADrawingTheEditorCannotOpenIsRefusedEveryWayIn(t *testing.T) {
	w := newTogether(t)
	post := func(path, token string, in any) string {
		b, err := json.Marshal(in)
		w.must(t, err)
		return w.answerTo(t, "POST", path, token, string(b))
	}
	id, d := w.reviewDrawing(t)
	d.File = w.reviewPut(t, w.anaToken, "map.excalidraw", media.TypeOctetStream, shutScene)
	namesTheShape(t, "a new drawing", post("/api/v1/artifacts/drawings", w.anaToken, spec.DrawingNewInput{DrawingInput: d, Title: "Map"}))
	namesTheShape(t, "a save", post("/api/v1/artifacts/"+id+"/drawing", w.anaToken, spec.DrawingSaveInput{DrawingInput: d, BaseVersion: 1}))
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	namesTheShape(t, "in a note", post("/api/v1/artifacts/"+note+"/note", w.anaToken, spec.NoteSaveInput{BaseVersion: 1, Body: "![Map](map.excalidraw)", Files: []media.FileRef{d.File}}))

	f := w.UploadAs(t, w.agent, "map.excalidraw", media.TypeOctetStream, []byte(shutScene))
	_, err := w.Library.Show(t.Context(), w.agent, library.ShowInput{Title: "Map", NewThread: true, RetryID: "shut", Attachments: []library.AttachmentInput{{File: &f}}})
	if err == nil || !strings.Contains(err.Error(), `"l1"`) {
		t.Errorf("a post: %v", err)
	}
	made := "/api/v1/artifacts/" + w.agentDrawing(t) + "/draw"
	if got := w.answerTo(t, "POST", made, w.agentKey, `{"base_version":1,"add":[{"id":"l1","type":"line","points":"0,0"}]}`); !strings.Contains(got, `"l1`) || !strings.HasPrefix(got, "400") {
		t.Errorf("draw: %s", got)
	}
	if got := w.answerTo(t, "POST", made, w.agentKey, `{"base_version":1,"add":[{"id":"l1","type":"line"}]}`); !strings.HasPrefix(got, "200") {
		t.Errorf("draw with id and type, as the docs promise: %s", got)
	}

	var key spec.HostKeyOutput
	w.mustCall(t, "POST", "/api/v1/host-keys", w.maiToken, spec.HostKeyInput{Label: "Other server"}, &key)
	scene := media.FileRef{Name: "map.excalidraw", Type: media.TypeOctetStream, Size: int64(len(shutScene)), SHA256: sha(shutScene)}
	w.mustCall(t, "POST", "/api/v1/incoming/uploads", key.Key, spec.UploadRequest{Files: []media.FileRef{scene}}, nil)
	w.Blobs.Put(scene.SHA256, []byte(shutScene))
	opened := scene
	opened.Drawing = &media.DrawingPictures{Shapes: 2}
	for way, f := range map[string]media.FileRef{"a copy nobody opened": scene, "a copy with its metadata": opened} {
		namesTheShape(t, way, post("/api/v1/incoming/copies", key.Key, spec.IncomingCopy{ID: kernel.NewID("sc"), Audience: "public",
			Origin: spec.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1}, Content: spec.CopyContent{Title: "Map", Kind: spec.KindDrawing, Version: 1,
				Post: spec.PostView{ID: "p_1", Seq: 1, Title: "Map", Attachments: []spec.AttachmentView{{File: &f}}}}}))
	}
}

// v0.3.13 took such drawings. One in a note must not keep people from changing
// the words around it.
func TestABrokenDrawingANoteAlreadyHasDoesNotStopItsWords(t *testing.T) {
	w := newTogether(t)
	f := w.reviewPut(t, w.anaToken, "map.excalidraw", media.TypeOctetStream, shutScene)
	var d spec.DraftOutput
	w.mustCall(t, "POST", "/api/v1/drafts", w.anaToken, spec.DraftInput{Title: "Trip", Body: "![Map](map.excalidraw)", Files: []media.FileRef{f}}, &d)
	var p spec.PublishOutput
	w.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", w.anaToken, nil, &p)
	b, err := json.Marshal(spec.NoteSaveInput{BaseVersion: 1, Body: "Read this. ![Map](map.excalidraw)", Files: []media.FileRef{f}})
	w.must(t, err)
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+p.ArtifactID+"/note", w.anaToken, string(b)); !strings.HasPrefix(got, "200") {
		t.Error(got)
	}
}
