package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// A file the account has on record isn't unpacked again: the .cadenza file's
// own bytes of it go unread, also in storage that takes any bytes. What another
// account stored is, and so is one whose bytes are gone from storage.
func TestOpenReadsNoFileTheAccountHas(t *testing.T) {
	page := []byte("<p>launch</p>")
	for name, c := range map[string]struct {
		unchecked, gone, opens bool
	}{
		"stored":                                 {opens: true},
		"stored where any bytes are taken":       {unchecked: true, opens: true},
		"on record, its bytes gone from storage": {gone: true},
	} {
		alex, mai := newSide(t, 1), newSide(t, 2)
		blobs := mai.countReads(t, c.unchecked)
		file := alex.exportPage(t, "Alex Le")
		if _, err := mai.open(t, file, true); err != nil {
			t.Fatal(err)
		}
		if c.gone {
			if err := mai.Blobs.Delete(ctx, sha(page)); err != nil {
				t.Fatal(err)
			}
		}
		clear(blobs.reads)
		// Whoever reads the page in this one notices.
		unread := swapFile(t, file, sha(page), bytes.Repeat([]byte("x"), len(page)))
		out, err := mai.open(t, unread, true)
		if opened := err == nil && out.Status == fileshare.OpenFileOpened; opened != c.opens || blobs.reads[sha(page)] != 0 {
			t.Errorf("%s: opened again %v (%v), its page read from storage %d times", name, opened, err, blobs.reads[sha(page)])
		}
		if got, ok := mai.Blobs.Get(sha(page)); ok && !bytes.Equal(got, page) {
			t.Errorf("%s: other bytes stored", name)
		}
	}
}

// onDisk is storage that has each file as one on disk.
type onDisk struct {
	fileshare.Blobs
	dir string
}

func (d onDisk) ReadBlob(ctx context.Context, sha string) (io.ReadCloser, error) {
	rc, err := d.Blobs.ReadBlob(ctx, sha)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(d.dir, sha)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return nil, err
	}
	return os.Open(path)
}

// Where storage has the .cadenza file as a file, it is read there and not
// copied first.
func TestOpenReadsAStoredFileInItsPlace(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	file := alex.exportPage(t, "Alex Le")
	mai.share = fileshare.NewService(fileshare.Deps{Library: mai.Library, Files: mai.Files, Blobs: onDisk{mai.Blobs, t.TempDir()},
		Settings: mai.Store.Settings(), Clock: mai.Clock, Key: ed25519.NewKeyFromSeed(make([]byte, 32)), TempDir: filepath.Join(t.TempDir(), "none")})
	out, err := mai.open(t, file, false)
	if err != nil || out.Status != fileshare.OpenFileNeedsOK {
		t.Fatalf("a first look: %+v %v", out, err)
	}
}
