package fileshare_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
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

func TestOpenRestoresStoredBytesFromCheckedFile(t *testing.T) {
	a, b := newSide(t, 1), newSide(t, 2)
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
