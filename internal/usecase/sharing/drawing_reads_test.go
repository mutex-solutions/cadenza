package sharing

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type drawingFiles struct {
	Files
	reads map[string]int
}

func (f drawingFiles) ConfirmCopy(context.Context, kernel.OwnerID, []media.FileRef) (files.CopyReader, error) {
	return f.read, nil
}
func (f drawingFiles) read(_ context.Context, h string, _ int64) ([]byte, error) {
	f.reads[h]++
	if h == "unopened" {
		return []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"line"}]}`), nil
	}
	if h == "scene" {
		return []byte(`{"type":"excalidraw","elements":[]}`), nil
	}
	return []byte("<svg/>"), nil
}

func TestDrawingCopyReadsEachFileOnce(t *testing.T) {
	f := drawingFiles{reads: map[string]int{}}
	s := &Service{d: Deps{Files: f}}
	a := library.AttachmentView{File: &media.FileRef{SHA256: "scene", Drawing: &media.DrawingPictures{SVG: "picture", SVGDark: "picture"}}}
	c := CopyContent{Post: library.PostView{Attachments: []library.AttachmentView{a, a}}}
	if err := s.confirmCopy(t.Context(), "owner", c); err != nil {
		t.Fatal(err)
	}
	if f.reads["scene"] != 1 || f.reads["picture"] != 1 {
		t.Errorf("reads: %v", f.reads)
	}
}

func TestUnopenedDrawingChecksShapesWithConfirmedReader(t *testing.T) {
	f := drawingFiles{reads: map[string]int{}}
	s := &Service{d: Deps{Files: f}}
	a := library.AttachmentView{File: &media.FileRef{Name: "plan.excalidraw", Type: media.TypeOctetStream, SHA256: "unopened"}}
	c := CopyContent{Kind: librarydomain.KindDrawing, Post: library.PostView{Attachments: []library.AttachmentView{a}}}
	err := s.confirmCopy(t.Context(), "owner", c)
	if !kernel.Is(err, kernel.KindInvalid) || f.reads["unopened"] != 1 {
		t.Fatalf("line without points: %v, reads: %v", err, f.reads)
	}
}

func TestUnopenedDrawingReadsEachSceneOnce(t *testing.T) {
	f := drawingFiles{reads: map[string]int{}}
	s := &Service{d: Deps{Files: f}}
	a := library.AttachmentView{File: &media.FileRef{Name: "plan.excalidraw", Type: media.TypeOctetStream, SHA256: "scene"}}
	c := CopyContent{Kind: librarydomain.KindDrawing, Post: library.PostView{Attachments: []library.AttachmentView{a, a}}}
	if err := s.confirmCopy(t.Context(), "owner", c); err != nil {
		t.Fatal(err)
	}
	if f.reads["scene"] != 1 {
		t.Fatalf("reads: %v", f.reads)
	}
}
