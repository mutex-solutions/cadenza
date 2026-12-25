package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// openWithID has a side open a file that gives its artifact this id, as a copy
// saved from another server.
func openWithID(t *testing.T, s *side, id string) (fileshare.OpenFileOutput, error) {
	t.Helper()
	data := []byte("<p>launch</p>")
	sum := sha256.Sum256(data)
	page := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeHTML, Name: "plan.html"}
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{ID: id, Title: "Launch plan", Kind: "upload", Version: 1,
		Files: []media.FileRef{page}}, Sender: cadenzafile.Sender{Name: "Alex"}}
	var file bytes.Buffer
	if err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{}, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
		func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/a.cadenza"
	if err := os.WriteFile(path, file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return s.share.OpenPath(ctx, s.owner, path, fileshare.OpenFileInput{Accept: true, Source: "https://cadenza.example.com"})
}

// An account that opened a file can move, with the longest id a file may give
// its artifact; a longer one is refused when the file is opened.
func TestAnAccountMovesWhateverIDAnOpenedFileHad(t *testing.T) {
	mai := newSide(t, 2)
	if _, err := openWithID(t, mai, strings.Repeat("t", 301)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a file with an endless id: %v", err)
	}
	id := strings.Repeat("t", 300)
	out, err := openWithID(t, mai, id)
	if err != nil || out.Status != fileshare.OpenFileOpened {
		t.Fatalf("open: %+v %v", out, err)
	}
	var export bytes.Buffer
	if err := mai.Accounts.Export(ctx, mai.owner, &export); err != nil {
		t.Fatal(err)
	}
	dst := newSide(t, 3)
	if _, err := dst.Accounts.Import(ctx, dst.owner, "", bytes.NewReader(export.Bytes()), int64(export.Len())); err != nil {
		t.Fatalf("the account can't be moved: %v", err)
	}
	if o, err := dst.share.Origin(ctx, dst.owner, out.ArtifactID); err != nil || o == nil || o.ArtifactID != id {
		t.Fatalf("moved with the origin %+v, %v", o, err)
	}
}
