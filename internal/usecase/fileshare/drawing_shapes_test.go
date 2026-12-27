package fileshare_test

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// A file from a server that took a line without points: opening it says which
// shape is wrong and adds nothing.
func TestOpeningAFileWithADrawingTheEditorCannotOpen(t *testing.T) {
	s := newSide(t, 1)
	files := []media.FileRef{
		s.Upload("map.webp", media.TypeWebP, []byte("preview")),
		s.Upload("map.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"l1","type":"line"}]}`)),
	}
	m := cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Map", Version: 1, Kind: librarydomain.KindDrawing, Files: files}}
	var file bytes.Buffer
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	if err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{}, key, s.Blobs.ReadBlob); err != nil {
		t.Fatal(err)
	}
	out, err := newSide(t, 2).open(t, file.Bytes(), true)
	if err == nil || !strings.Contains(err.Error(), `"l1"`) || out.ArtifactID != "" {
		t.Errorf("opened %q: %v", out.ArtifactID, err)
	}
}
