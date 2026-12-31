package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func openSignedArtifact(t *testing.T, s *side, a cadenzafile.Artifact, contents map[string][]byte) string {
	t.Helper()
	out, err := s.open(t, signedArtifact(t, a, contents), true)
	if err != nil {
		t.Fatal(err)
	}
	return out.ArtifactID
}

func signedArtifact(t *testing.T, a cadenzafile.Artifact, contents map[string][]byte) []byte {
	t.Helper()
	m := cadenzafile.Manifest{Artifact: a, Sender: cadenzafile.Sender{Name: "Alex"}}
	var file bytes.Buffer
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{}, key, func(_ context.Context, sha string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(contents[sha])), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

func oldRef(name, kind string, data []byte) media.FileRef {
	sum := sha256.Sum256(data)
	return media.FileRef{Name: name, Type: kind, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

func TestOpenOldFileNames(t *testing.T) {
	s := newSide(t, 2)
	data := []byte("<p>launch</p>")
	ref := oldRef("plan\n\t\u202e.html", media.TypeHTML, data)
	a := cadenzafile.Artifact{ID: "t_plan", Title: "Plan", Kind: "upload", Version: 1, Files: []media.FileRef{ref}}
	id := openSignedArtifact(t, s, a, map[string][]byte{ref.SHA256: data})
	v, err := s.Library.ThreadView(ctx, s.owner, id)
	if err != nil {
		t.Fatal(err)
	}
	got := v.Posts[0].Attachments[0].File
	b, _ := s.Blobs.Get(got.SHA256)
	if got.Name != "plan___.html" || !bytes.Equal(b, data) {
		t.Errorf("opened %q: %s", got.Name, b)
	}
}

func TestOpenOldBlockFileNames(t *testing.T) {
	s := newSide(t, 2)
	pixels := []byte("pixels")
	picture := oldRef("before\n\u202e.webp", media.TypeWebP, pixels)
	b, _ := json.Marshal(picture)
	value := `{"file":` + string(b) + `}`
	raw := []byte(`{"template":"ui-change","data":{"after":` + value + `},
 "view":{"template":"ui-change","slots":[{"name":"after","block":"image","label":"After","value":` + value + `}]}}`)
	view := oldRef("block.json", media.TypeOctetStream, raw)
	a := cadenzafile.Artifact{ID: "t_plan", Title: "Plan", Kind: "post", Version: 1,
		BlockFiles: []media.FileRef{picture}, Blocks: []cadenzafile.Block{{View: view}}}
	id := openSignedArtifact(t, s, a, map[string][]byte{picture.SHA256: pixels, view.SHA256: raw})
	ex, err := s.Library.Export(ctx, s.owner, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	block := ex.Blocks[0]
	if block.Problem != "" || !bytes.Contains(block.Data, []byte("before__.webp")) || !bytes.Contains(block.View, []byte("before__.webp")) {
		t.Errorf("old block: %s %s", block.Data, block.View)
	}
}
