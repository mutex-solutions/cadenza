package sharing

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type drawingFiles struct {
	Files
	reads map[string]int
}

func (f drawingFiles) Confirm(context.Context, kernel.OwnerID, []media.FileRef) error { return nil }
func (f drawingFiles) Read(_ context.Context, _ kernel.OwnerID, h string, _ int64) ([]byte, error) {
	f.reads[h]++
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
