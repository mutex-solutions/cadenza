package fileshare_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (s *side) reviewDrawing(t *testing.T, word string, photo media.FileRef) (string, library.DrawingInput) {
	t.Helper()
	scene := `{"type":"excalidraw","elements":[{"id":"t","type":"text","text":"` + word + `"},{"id":"i","type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:` + photo.SHA256 + `"}}}`
	in := library.DrawingInput{
		File:    s.Upload("map.excalidraw", media.TypeOctetStream, []byte(scene)),
		PNG:     s.Upload("map.png", media.TypePNG, []byte("png of "+word)),
		SVG:     s.Upload("map.svg", media.TypeOctetStream, []byte("<svg><text>"+word+"</text></svg>")),
		SVGDark: s.Upload("dark.svg", media.TypeOctetStream, []byte("<svg><g><text>"+word+"</text></g></svg>")),
		Inside:  []media.FileRef{photo}, Box: []float64{0, 0, 10, 10},
	}
	v, err := s.Library.NewDrawing(ctx, s.owner, library.UploadArtifactInput{Title: word}, in)
	if err != nil {
		t.Fatal(err)
	}
	return v.ArtifactID, in
}

// A drawing with a photo in it, exported as a .cadenza file and opened on
// another server. The scene names the photo by its hash, so the photo has to
// come along, or the scene has to carry it: else the opened drawing has a
// hole where the photo was, and nobody can put it back.
func TestReviewExportedDrawingKeepsThePhotoInside(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	photo := alex.Upload("photo.png", media.TypePNG, []byte("the photo inside"))
	id, _ := alex.reviewDrawing(t, "Plan", photo)
	out, err := alex.share.Export(ctx, alex.owner, id, fileshare.ExportFileInput{SenderName: "Alex"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := alex.Blobs.Get(out.File.SHA256)
	opened, err := mai.open(t, data, true)
	if err != nil {
		t.Fatal(err)
	}
	posts, err := mai.Store.Library().ListPosts(ctx, mai.owner, opened.ArtifactID)
	if err != nil || len(posts) == 0 {
		t.Fatalf("opened: %v, %d versions", err, len(posts))
	}
	for _, a := range posts[len(posts)-1].Attachments {
		if a.File == nil || !strings.HasSuffix(a.File.Name, ".excalidraw") {
			continue
		}
		scene, _ := mai.Blobs.Get(a.File.SHA256)
		if _, has := mai.Blobs.Get(photo.SHA256); strings.Contains(string(scene), "file:"+photo.SHA256) && !has {
			t.Errorf("the opened drawing names photo %s…, which did not come with the file (%d files came)", photo.SHA256[:12], opened.Files)
		}
		return
	}
	t.Error("the opened artifact has no drawing file")
}

// The files only a drawing's metadata names (both vector pictures and the
// photo inside) stay while a version uses them, also through the hourly
// sweep, and go from storage once the drawing is deleted for good. A file
// another artifact uses stays.
func TestReviewDrawingFilesGoWithTheDrawing(t *testing.T) {
	s := newSide(t, 1)
	photo := s.Upload("photo.png", media.TypePNG, []byte("a photo in two drawings"))
	own := s.Upload("own.png", media.TypePNG, []byte("a photo in one drawing"))
	gone, a := s.reviewDrawing(t, "Goes", own)
	_, b := s.reviewDrawing(t, "Stays", photo)
	// A second version of the first drawing: other pictures, the shared photo.
	x, err := s.Library.Resolve(ctx, library.Caller{Account: s.owner}, gone, librarydomain.RoleEdit)
	if err != nil {
		t.Fatal(err)
	}
	second := a
	second.Inside = []media.FileRef{photo}
	second.File = s.Upload("map.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"i","type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:`+photo.SHA256+`"}}}`))
	second.SVG = s.Upload("map.svg", media.TypeOctetStream, []byte("<svg><text>second</text></svg>"))
	second.BaseVersion = 1
	if v, err := s.Library.SaveDrawing(ctx, x, second); err != nil || v.Version != 2 {
		t.Fatalf("second version: %+v %v", v, err)
	}
	all := map[string]string{"scene 1": a.File.SHA256, "png": a.PNG.SHA256, "svg 1": a.SVG.SHA256, "dark svg": a.SVGDark.SHA256, "photo of version 1": own.SHA256,
		"scene 2": second.File.SHA256, "svg 2": second.SVG.SHA256}
	kept := map[string]string{"photo both use": photo.SHA256, "other scene": b.File.SHA256, "other svg": b.SVG.SHA256, "other dark svg": b.SVGDark.SHA256, "other png": b.PNG.SHA256}
	if _, err := s.Library.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	for name, h := range all {
		if _, ok := s.Blobs.Get(h); !ok {
			t.Errorf("%s was dropped while its drawing is there", name)
		}
	}
	if err := s.Library.Delete(ctx, s.owner, gone); err != nil {
		t.Fatal(err)
	}
	s.Clock.Advance(library.DeleteGrace + time.Hour)
	if res, err := s.Library.Sweep(ctx); err != nil || res.Purged != 1 {
		t.Fatalf("sweep: %+v %v", res, err)
	}
	for name, h := range all {
		if _, ok := s.Blobs.Get(h); ok {
			t.Errorf("%s is still stored after its drawing was deleted for good", name)
		}
	}
	for name, h := range kept {
		if _, ok := s.Blobs.Get(h); !ok {
			t.Errorf("%s of a drawing that is still there was dropped", name)
		}
	}
}
