package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The owner's uploads and canvases over HTTP: every call reaches its use
// case with the right status, and agents read only what was published.
func TestOwnerArtifactsOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	h.mustCall(t, "POST", "/api/v1/access/level", owner, spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	pdf := media.FileRef{SHA256: sha("plan"), Size: 4, Type: media.TypePDF, Name: "plan.pdf"}
	h.upload(t, owner, pdf, []byte("plan"))

	var up spec.PublishOutput
	if code, e := h.call(t, "POST", "/api/v1/artifacts/uploads", owner, spec.UploadArtifactInput{Files: []media.FileRef{pdf}}, &up); code != http.StatusCreated {
		t.Fatalf("upload: %d %+v", code, e)
	}
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", owner, spec.DraftInput{Title: "Copy rules", Body: "One step"}, &d)
	var list spec.DraftList
	h.mustCall(t, "GET", "/api/v1/drafts", owner, nil, &list)
	var one spec.Draft
	h.mustCall(t, "GET", "/api/v1/drafts/"+d.ID, owner, nil, &one)
	if len(list.Drafts) != 1 || one.Body != "One step" {
		t.Fatalf("drafts %+v %+v", list, one)
	}
	if code, _ := h.call(t, "GET", "/api/v1/artifacts", agent, nil, nil); code != http.StatusOK {
		t.Fatalf("list: %d", code)
	}
	var canvas spec.PublishOutput
	if code, e := h.call(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", owner, nil, &canvas); code != http.StatusCreated || canvas.Version != 1 {
		t.Fatalf("publish: %d %+v %+v", code, e, canvas)
	}
	var read spec.ArtifactContent
	h.mustCall(t, "GET", "/api/v1/artifacts/"+canvas.ArtifactID, agent, nil, &read)
	if read.Artifact.Kind != spec.KindCanvas || read.Artifact.Version != 1 || read.Artifact.Author != spec.AuthorOwner {
		t.Fatalf("an agent reads the canvas at level 4: %+v", read.Artifact)
	}
	h.mustCall(t, "POST", "/api/v1/artifacts/"+canvas.ArtifactID+"/rename", owner, spec.RenameArtifactInput{Title: "Checkout copy"}, nil)
	h.mustCall(t, "POST", "/api/v1/artifacts/"+canvas.ArtifactID+"/unpublish", owner, nil, nil)
	if code, _ := h.call(t, "GET", "/api/v1/artifacts/"+canvas.ArtifactID, agent, nil, nil); code != http.StatusNotFound {
		t.Fatalf("unpublished: %d", code)
	}
	h.mustCall(t, "POST", "/api/v1/artifacts/"+canvas.ArtifactID+"/publish", owner, nil, nil)
	h.mustCall(t, "GET", "/api/v1/artifacts/"+canvas.ArtifactID, agent, nil, &read)
	if read.Artifact.Title != "Checkout copy" {
		t.Fatalf("agents see the new name: %+v", read.Artifact)
	}
	h.mustCall(t, "DELETE", "/api/v1/artifacts/"+up.ArtifactID, owner, nil, nil)
	if code, _ := h.call(t, "GET", "/api/v1/threads/"+up.ArtifactID, owner, nil, nil); code != http.StatusNotFound {
		t.Fatalf("deleted: %d", code)
	}
	for _, c := range []struct {
		method, path string
		in           any
		want         int
	}{
		{"POST", "/api/v1/artifacts/" + made[0] + "/rename", spec.RenameArtifactInput{Title: "x"}, http.StatusForbidden},
		{"DELETE", "/api/v1/artifacts/t_missing", nil, http.StatusNotFound},
		{"POST", "/api/v1/artifacts/t_missing/unpublish", nil, http.StatusNotFound},
		{"POST", "/api/v1/artifacts/uploads", spec.UploadArtifactInput{}, http.StatusBadRequest},
		{"DELETE", "/api/v1/drafts/d_missing", nil, http.StatusNotFound},
	} {
		if code, e := h.call(t, c.method, c.path, owner, c.in, nil); code != c.want {
			t.Errorf("%s %s: %d %+v, want %d", c.method, c.path, code, e, c.want)
		}
	}
}

func TestRenameBeforeFirstSaveOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", owner, spec.DraftInput{Title: "Old", Body: "first"}, &d)
	var c spec.PublishOutput
	h.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", owner, nil, &c)
	h.mustCall(t, "POST", "/api/v1/artifacts/"+c.ArtifactID+"/rename", owner, spec.RenameArtifactInput{Title: "New"}, nil)
	in := map[string]any{"artifact_id": c.ArtifactID, "title": "Old", "base_title": "Old", "body": "typed", "revision": 0, "base_version": 1}
	var saved map[string]any
	h.mustCall(t, "POST", "/api/v1/drafts", owner, in, &saved)
	if saved["title"] != "New" {
		t.Fatalf("saved title: %v, want New", saved["title"])
	}
}

// Publishing or discarding a draft names its revision in the query; apps before 0.3.2 name none.
func TestDraftRevisionsOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", owner, spec.DraftInput{Title: "Copy rules", Body: "One step"}, &d)
	var list spec.DraftList
	h.mustCall(t, "GET", "/api/v1/drafts", owner, nil, &list)
	var one spec.Draft
	h.mustCall(t, "GET", "/api/v1/drafts/"+d.ID, owner, nil, &one)
	if !list.Revisions || d.Revision != one.Revision {
		t.Fatalf("revisions: %+v %+v %+v", list, d, one)
	}
	for query, want := range map[string]int{"9": http.StatusConflict, "x": http.StatusBadRequest} {
		if code, e := h.call(t, "POST", "/api/v1/drafts/"+d.ID+"/publish?revision="+query, owner, nil, nil); code != want {
			t.Fatalf("publish revision %s: %d %+v", query, code, e)
		}
		if code, e := h.call(t, "DELETE", "/api/v1/drafts/"+d.ID+"?revision="+query, owner, nil, nil); code != want {
			t.Fatalf("discard revision %s: %d %+v", query, code, e)
		}
	}
	if code, e := h.call(t, "POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d", d.ID, d.Revision), owner, nil, nil); code != http.StatusCreated {
		t.Fatalf("publish its revision: %d %+v", code, e)
	}
	first := spec.DraftInput{NewID: kernel.NewID("d"), Title: "Copy rules", Body: "One step"}
	h.mustCall(t, "POST", "/api/v1/drafts", owner, first, &d)
	if code, e := h.call(t, "POST", "/api/v1/drafts", owner, first, nil); d.ID != first.NewID || code != http.StatusConflict {
		t.Fatalf("a first save sent twice: %s, then %d %+v", d.ID, code, e)
	}
}

// An editor names the published version it began on. Its draft keeps that number for whoever opens it next, and a
// version published since stops the publish, also from an app from before 0.3.5, which names none.
func TestPublishStopsOnANewerVersionOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	save := func(in map[string]any) (d spec.DraftOutput) {
		t.Helper()
		in["title"], in["revision"] = "Copy rules", d.Revision
		h.mustCall(t, "POST", "/api/v1/drafts", owner, in, &d)
		return d
	}
	publish := func(d spec.DraftOutput, query string) (int, spec.ErrorBody, spec.PublishOutput) {
		t.Helper()
		var out spec.PublishOutput
		code, e := h.call(t, "POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d%s", d.ID, d.Revision, query), owner, nil, &out)
		return code, e, out
	}
	_, _, first := publish(save(map[string]any{"body": "line one"}), "")
	canvas := first.ArtifactID
	if code, e, _ := publish(save(map[string]any{"artifact_id": canvas, "body": "PHONE", "base_version": 1}), "&base_version=1"); code != http.StatusCreated {
		t.Fatalf("publish on the version it began on: %d %+v", code, e)
	}

	late := save(map[string]any{"artifact_id": canvas, "body": "WEB", "base_version": 1})
	if code, e, _ := publish(late, "&base_version=1"); code != http.StatusConflict || e.ArtifactID != canvas {
		t.Fatalf("publish over a newer version: %d %+v, want a conflict that names %s", code, e, canvas)
	}
	var kept map[string]any
	h.mustCall(t, "GET", "/api/v1/drafts/"+late.ID, owner, nil, &kept)
	if kept["body"] != "WEB" || kept["base_version"] != float64(1) {
		t.Fatalf("the draft is %v, want its text and the version it began on", kept)
	}
	for _, bad := range []string{"x", "-1"} {
		if code, e, _ := publish(late, "&base_version="+bad); code != http.StatusBadRequest || e.Fix == "" {
			t.Fatalf("publish on version %s: %d %+v, want invalid with a fix", bad, code, e)
		}
	}
	in := spec.DraftInput{Title: "Copy rules", BaseVersion: -1}
	if code, e := h.call(t, "POST", "/api/v1/drafts", owner, in, nil); code != http.StatusBadRequest || e.Fix == "" {
		t.Fatalf("save on version -1: %d %+v, want invalid with a fix", code, e)
	}
	if code, e, _ := publish(late, ""); code != http.StatusConflict || !strings.Contains(e.Fix, "update the app") {
		t.Fatalf("publish over a newer version by an app that names none: %d %+v, want a conflict that says to update", code, e)
	}
	h.mustCall(t, "DELETE", "/api/v1/drafts/"+late.ID, owner, nil, nil)
	if code, e, out := publish(save(map[string]any{"artifact_id": canvas, "body": "OLD"}), ""); code != http.StatusCreated || out.Version != 3 {
		t.Fatalf("publish by an app that names no version, begun on the newest one: %d %+v %+v", code, e, out)
	}
}

// Attaching an upload to an answer opens it to the asking agent's machine,
// and the agent's inbox names it.
func TestAttachToAnswerOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	pdf := media.FileRef{SHA256: sha("guide"), Size: 5, Type: media.TypePDF, Name: "guide.pdf"}
	h.upload(t, owner, pdf, []byte("guide"))
	var up spec.PublishOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/uploads", owner, spec.UploadArtifactInput{Title: "Brand guide", Files: []media.FileRef{pdf}}, &up)
	if code, _ := h.call(t, "GET", "/api/v1/artifacts/"+up.ArtifactID, agent, nil, nil); code != http.StatusForbidden {
		t.Fatalf("level 2 does not cover it: %d", code)
	}
	var q spec.AskOutput
	h.mustCall(t, "POST", "/api/v1/questions", agent, spec.AskInput{Why: "test reason", IfYes: "go on", IfNo: "stop", ThreadID: made[2], Text: "Colours?", RetryID: "q"}, &q)
	h.mustCall(t, "POST", "/api/v1/questions/"+q.QuestionID+"/answer", owner, spec.AnswerInput{Text: "See the guide",
		Artifacts: []string{up.ArtifactID}}, nil)
	if code, _ := h.call(t, "GET", "/api/v1/artifacts/"+up.ArtifactID, agent, nil, nil); code != http.StatusOK {
		t.Fatalf("attached, it opens: %d", code)
	}
	if code, _ := h.call(t, "GET", "/api/v1/files/"+pdf.SHA256, agent, nil, nil); code != http.StatusOK {
		t.Fatalf("and so does its file: %d", code)
	}
	var in spec.ResponsesOutput
	h.mustCall(t, "GET", "/api/v1/responses", agent, nil, &in)
	if len(in.Items) != 1 || len(in.Items[0].Artifacts) != 1 || in.Items[0].Artifacts[0] != up.ArtifactID {
		t.Fatalf("inbox %+v", in)
	}
}
