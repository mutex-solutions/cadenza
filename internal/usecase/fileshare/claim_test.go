package fileshare_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// A .cadenza file whose manifest names a file the server already stores for
// someone else, but carries other bytes under that name, opens nothing: the
// bytes inside are checked against the hash even when the server has them,
// so a signed manifest naming a hash can't hand over another account's file.
func TestOpenChecksFilesTheServerAlreadyHas(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	file := alex.exportPage(t, "Alex Le")
	page := []byte("<p>launch</p>")
	mai.Blobs.Put(sha(page), page) // stored on mai's server for another account
	forged := swapFile(t, file, sha(page), bytes.Repeat([]byte("x"), len(page)))
	if _, err := mai.open(t, forged, true); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("a forged file opened: %v", err)
	}
	if _, err := mai.Files.DownloadURL(ctx, mai.owner, sha(page), ""); err == nil {
		t.Fatal("the forged file gave mai the stored bytes")
	}
}

// swapFile replaces the bytes of one file inside a .cadenza file, keeping
// the signed manifest.
func swapFile(t *testing.T, file []byte, hash string, data []byte) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range z.File {
		rc, _ := e.Open()
		b, _ := io.ReadAll(rc)
		if e.Name == "files/"+hash {
			b = data
		}
		fw, _ := w.Create(e.Name)
		_, _ = fw.Write(b)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func sha(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// countedBlobs counts the reads of each stored file; unchecked is a store that
// takes any bytes under a hash.
type countedBlobs struct {
	*testkit.Blobs
	unchecked bool
	reads     map[string]int
}

func (b *countedBlobs) VerifiesHash() bool { return !b.unchecked }

func (b *countedBlobs) ReadBlob(ctx context.Context, sha string) (io.ReadCloser, error) {
	b.reads[sha]++
	return b.Blobs.ReadBlob(ctx, sha)
}

func (s *side) countReads(t *testing.T, unchecked bool) *countedBlobs {
	b := &countedBlobs{Blobs: s.Blobs, unchecked: unchecked, reads: map[string]int{}}
	s.share = fileshare.NewService(fileshare.Deps{Library: s.Library, Files: s.Files, Blobs: b, Settings: s.Store.Settings(),
		Clock: s.Clock, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32)), TempDir: t.TempDir()})
	return b
}

// Where storage takes any bytes under a hash, other bytes stored under a
// file's hash are replaced by the file's own.
func TestOpenRestoresStoredBytesFromCheckedFile(t *testing.T) {
	a, b := newSide(t, 1), newSide(t, 2)
	b.countReads(t, true)
	file := a.exportPage(t, "Sender")
	page := []byte("<p>launch</p>")
	b.Blobs.Put(sha(page), bytes.Repeat([]byte("x"), len(page)))
	if _, err := b.open(t, file, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.Blobs.Get(sha(page)); !bytes.Equal(got, page) {
		t.Fatal("opened different stored bytes")
	}
}

// Storage that checks hashes itself is not read for a file it already has.
func TestOpenReadsNoStoredFileWhereStorageChecksHashes(t *testing.T) {
	a, b := newSide(t, 1), newSide(t, 2)
	blobs := b.countReads(t, false)
	file := a.exportPage(t, "Sender")
	page := []byte("<p>launch</p>")
	b.Blobs.Put(sha(page), page)
	if _, err := b.open(t, file, true); err != nil {
		t.Fatal(err)
	}
	if n := blobs.reads[sha(page)]; n != 0 {
		t.Fatalf("read a file storage already has %d times", n)
	}
}
