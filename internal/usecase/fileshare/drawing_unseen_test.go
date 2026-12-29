package fileshare_test

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const unseenScene = `{"type":"excalidraw","elements":[{"id":"t","type":"text","text":"Checkout"}]}`

// drawingFile is what a server writes for a drawing nobody has looked at yet:
// its scene and the photos inside, without a picture of it.
func (s *side) drawingFile(t *testing.T, kind string, files ...media.FileRef) []byte {
	t.Helper()
	m := cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"},
		Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Flow", Version: 1, Kind: kind, Files: files}}
	var file bytes.Buffer
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	if err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{Body: "Checkout"}, key, s.Blobs.ReadBlob); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

func (s *side) scene(name, data string) media.FileRef {
	return s.Upload(name, media.TypeOctetStream, []byte(data))
}

// openedFiles are the files of the only version of an opened artifact.
func (s *side) openedFiles(t *testing.T, id string) (kind string, files []media.FileRef) {
	t.Helper()
	v, err := s.Library.ThreadView(ctx, s.owner, id)
	if err != nil || len(v.Posts) != 1 {
		t.Fatalf("%d versions, %v", len(v.Posts), err)
	}
	for _, a := range v.Posts[0].Attachments {
		files = append(files, *a.File)
	}
	return v.Thread.Kind, files
}

func (s *side) mustOpen(t *testing.T, file []byte) string {
	t.Helper()
	out, err := s.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	return out.ArtifactID
}

func (s *side) exported(t *testing.T, id string) ([]byte, library.Exported) {
	t.Helper()
	ex, err := s.Library.Export(ctx, s.owner, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.share.Export(ctx, s.owner, id, fileshare.ExportFileInput{SenderName: "Mai"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := s.Blobs.Get(out.File.SHA256)
	return data, ex
}

func (s *side) views(version int) library.DrawingInput {
	return library.DrawingInput{BaseVersion: version, Box: []float64{0, 0, 10, 10},
		PNG:     s.Upload("map.png", media.TypePNG, []byte("png")),
		SVG:     s.Upload("map.svg", media.TypeOctetStream, []byte("<svg/>")),
		SVGDark: s.Upload("dark.svg", media.TypeOctetStream, []byte("<svg><g/></svg>"))}
}

func (s *side) keepPictures(t *testing.T, id string) error {
	t.Helper()
	x, err := s.Library.Resolve(ctx, library.Caller{Account: s.owner}, id, librarydomain.RoleEdit)
	if err != nil {
		t.Fatal(err)
	}
	return s.Library.DrawingPictures(ctx, x, s.views(1))
}

// A drawing exported before anybody looked at it opens as a drawing whose
// picture is missing. The first look stores it, and it goes along from then on.
func TestDrawingWithoutPictureOpensAsDrawing(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	id := mai.mustOpen(t, alex.drawingFile(t, librarydomain.KindDrawing, alex.scene("flow.excalidraw", unseenScene)))
	kind, files := mai.openedFiles(t, id)
	if kind != librarydomain.KindUpload || len(files) != 1 || files[0].Drawing == nil || files[0].Drawing.Shapes != 1 {
		t.Fatalf("opened as %s with %+v", kind, files)
	}
	if err := mai.keepPictures(t, id); err != nil {
		t.Fatal(err)
	}
	if _, files = mai.openedFiles(t, id); len(files) != 2 || files[0].Type != media.TypePNG || files[1].Drawing.SVG == "" {
		t.Fatalf("after the first look: %+v", files)
	}
	withPicture, ex := mai.exported(t, id)
	if ex.Kind != librarydomain.KindDrawing || len(ex.Files) != 2 {
		t.Errorf("exported with its picture as %s with %d files", ex.Kind, len(ex.Files))
	}
	if _, files = alex.openedFiles(t, alex.mustOpen(t, withPicture)); len(files) != 2 {
		t.Errorf("back on the first server: %d files", len(files))
	}
}

// Passed on before anybody looked it is still a drawing, and the readable page
// in the file says what is missing.
func TestOpenedDrawingIsPassedOnAsDrawing(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	id := mai.mustOpen(t, alex.drawingFile(t, librarydomain.KindDrawing, alex.scene("flow.excalidraw", unseenScene)))
	again, ex := mai.exported(t, id)
	if ex.Kind != librarydomain.KindDrawing || len(ex.Files) != 1 {
		t.Errorf("exported again as %s with %d files", ex.Kind, len(ex.Files))
	}
	if page := pageOf(t, again); !strings.Contains(page, "This file has no picture of the drawing.") {
		t.Errorf("the readable page doesn't say that the picture is missing: %s", page)
	}
	if snap, err := mai.Library.Snapshot(ctx, mai.owner, id, 0); err != nil || snap.Kind != librarydomain.KindDrawing {
		t.Errorf("a copy goes out as %s, %v", snap.Kind, err)
	}
}

func pageOf(t *testing.T, file []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An agent that changes a drawing with photos leaves a version without a
// picture. The photos belong inside the drawing, not beside it, however many.
func TestDrawingWithoutPictureKeepsItsPhotos(t *testing.T) {
	for _, n := range []int{1, 20} {
		alex, mai := newSide(t, 1), newSide(t, 2)
		var photos []media.FileRef
		var elements, named []string
		for i := range n {
			p := alex.Upload("photo.png", media.TypePNG, []byte(fmt.Sprint("photo ", i)))
			photos = append(photos, p)
			elements = append(elements, fmt.Sprintf(`{"id":"i%d","type":"image","fileId":"p%d"}`, i, i))
			named = append(named, fmt.Sprintf(`"p%d":{"dataURL":"file:%s"}`, i, p.SHA256))
		}
		scene := alex.scene("map.excalidraw", `{"type":"excalidraw","elements":[`+strings.Join(elements, ",")+`],"files":{`+strings.Join(named, ",")+`}}`)
		id := mai.mustOpen(t, alex.drawingFile(t, librarydomain.KindDrawing, append([]media.FileRef{scene}, photos...)...))
		_, files := mai.openedFiles(t, id)
		if len(files) != 1 || files[0].Drawing == nil || len(files[0].Drawing.Inside) != n {
			t.Fatalf("%d photos: opened with %d files, %+v", n, len(files), files[0].Drawing)
		}
		if _, ex := mai.exported(t, id); len(ex.Files) != n+1 {
			t.Errorf("%d photos: exported again with %d files", n, len(ex.Files))
		}
		// The hourly sweep keeps what only the drawing names.
		if _, err := mai.Library.Sweep(ctx); err != nil {
			t.Fatal(err)
		}
		for _, p := range photos {
			if _, ok := mai.Blobs.Get(p.SHA256); !ok {
				t.Errorf("%d photos: %s is gone", n, p.SHA256[:12])
			}
		}
		if err := mai.keepPictures(t, id); err != nil {
			t.Fatalf("%d photos: %v", n, err)
		}
		if _, ex := mai.exported(t, id); len(ex.Files) != n+2 {
			t.Errorf("%d photos: exported with the picture and %d files", n, len(ex.Files))
		}
	}
}

// A scene somebody uploaded as a file stays the file it was, here and in a
// file, and so does a drawing that lacks a photo.
func TestSceneThatIsNoDrawingStaysAFile(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	holed := `{"type":"excalidraw","elements":[],"files":{"p":{"dataURL":"file:` + strings.Repeat("a", 64) + `"}}}`
	for name, file := range map[string][]byte{
		"an uploaded scene":         alex.drawingFile(t, librarydomain.KindUpload, alex.scene("flow.excalidraw", unseenScene)),
		"a drawing without a photo": alex.drawingFile(t, librarydomain.KindDrawing, alex.scene("flow.excalidraw", holed)),
	} {
		id := mai.mustOpen(t, file)
		if _, files := mai.openedFiles(t, id); len(files) != 1 || files[0].Drawing != nil {
			t.Errorf("%s: opened with %+v", name, files)
		}
		if err := mai.keepPictures(t, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: takes a drawing's picture: %v", name, err)
		}
	}
}

// The CLI and MCP post a drawing the same way: exported at once, it opens
// elsewhere as the drawing it is.
func TestAgentsDrawingExportedAtOnceOpensAsDrawing(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	_, agent := alex.Session(t, alex.Machine(t, "vm0"), "author")
	f := alex.UploadAs(t, agent, "flow.excalidraw", media.TypeOctetStream, []byte(unseenScene))
	made, err := alex.Library.Show(ctx, agent, library.ShowInput{Title: "Flow", NewThread: true, RetryID: "r_flow",
		Attachments: []library.AttachmentInput{{File: &f}}})
	if err != nil {
		t.Fatal(err)
	}
	file, ex := alex.exported(t, made.ThreadID)
	if ex.Kind != librarydomain.KindDrawing || len(ex.Files) != 1 {
		t.Fatalf("exported as %s with %d files", ex.Kind, len(ex.Files))
	}
	id := mai.mustOpen(t, file)
	if _, files := mai.openedFiles(t, id); len(files) != 1 || files[0].Drawing == nil {
		t.Fatalf("opened with %+v", files)
	}
	if err := mai.keepPictures(t, id); err != nil {
		t.Error(err)
	}
}
