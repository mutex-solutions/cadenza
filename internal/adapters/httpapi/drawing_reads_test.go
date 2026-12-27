package httpapi_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type drawingReads struct {
	library.Store
	library.Files
	writing bool
	reads   map[string]int
	t       *testing.T
}

func (d *drawingReads) InTx(ctx context.Context, fn func(library.Repo) error) error {
	d.writing = true
	defer func() { d.writing = false }()
	return d.Store.InTx(ctx, fn)
}

func (d *drawingReads) ReadConfirmed(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error) {
	if d.writing {
		d.t.Errorf("read %s during write", ref.Name)
	}
	d.reads[ref.SHA256]++
	if d.reads[ref.SHA256] > 1 {
		d.t.Errorf("read %s twice", ref.Name)
	}
	return d.Files.ReadConfirmed(ctx, ref, limit)
}

func TestDrawingPicturesReadOnceBeforeWrite(t *testing.T) {
	w := newTogether(t)
	id := w.agentDrawing(t)
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.ana}, id, librarydomain.RoleEdit)
	w.must(t, err)
	in := specmap.DrawingFromSpec(w.reviewScene(t, w.anaToken, "pictures"))
	in.BaseVersion = 1
	in.SVGDark = in.SVG
	d := &drawingReads{Store: w.Store.Library(), Files: w.Files, reads: map[string]int{}, t: t}
	w.must(t, w.overWithFiles(d, d).DrawingPictures(t.Context(), x, in))
	if len(d.reads) != 2 {
		t.Errorf("expected scene and picture, got %v", d.reads)
	}
}

func TestDrawingInNoteReadOnceBeforeWrite(t *testing.T) {
	w := newTogether(t)
	id, _ := w.sharedNote(t, w.anaToken, "Trip")
	x := w.editor(t, id)
	f := w.reviewScene(t, w.maiToken, "map").File
	g := f
	g.Name = "again.excalidraw"
	d := &drawingReads{Store: w.Store.Library(), Files: w.Files, reads: map[string]int{}, t: t}
	_, err := w.overWithFiles(d, d).SaveNote(t.Context(), x, library.NoteSave{BaseVersion: 1, Body: "Map", Files: []media.FileRef{f, g}})
	w.must(t, err)
	if d.reads[f.SHA256] != 1 {
		t.Errorf("scene reads: %v", d.reads)
	}
}

func TestDrawingInAgentNoteReadBeforeWrite(t *testing.T) {
	w := newTogether(t)
	id, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.mustCall(t, "POST", "/api/v1/grants", w.anaToken, map[string]any{"artifact_id": id, "scope": "session", "subject_id": w.agent.SessionID, "can_edit": true}, nil)
	f := w.UploadAs(t, w.agent, "map.excalidraw", media.TypeOctetStream, []byte(drawingScene))
	photo := w.UploadAs(t, w.agent, "photo.png", media.TypePNG, []byte("pixels"))
	d := &drawingReads{Store: w.Store.Library(), Files: w.Files, reads: map[string]int{}, t: t}
	_, err := w.overWithFiles(d, d).Show(t.Context(), w.agent, library.ShowInput{ThreadID: id, BaseVersion: 1, RetryID: "agent-note", Title: "Trip", Summary: "Map", Attachments: []library.AttachmentInput{{File: &f}, {File: &photo}}})
	w.must(t, err)
	if d.reads[f.SHA256] != 1 {
		t.Errorf("scene reads: %v", d.reads)
	}
}
