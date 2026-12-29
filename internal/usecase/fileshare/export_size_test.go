package fileshare_test

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// countedFiles counts the bytes an export reads from storage.
type countedFiles struct {
	fileshare.Files
	read *atomic.Int64
}

func (c countedFiles) Open(ctx context.Context, owner kernel.OwnerID, sha string) (io.ReadCloser, error) {
	r, err := c.Files.Open(ctx, owner, sha)
	if err != nil {
		return nil, err
	}
	return countedReader{r, c.read}, nil
}

type countedReader struct {
	io.ReadCloser
	read *atomic.Int64
}

func (c countedReader) Read(b []byte) (int, error) {
	n, err := c.ReadCloser.Read(b)
	c.read.Add(int64(n))
	return n, err
}

func TestExportReadsNoMoreThanFits(t *testing.T) {
	noise := func(seed byte, n int) []byte {
		b := make([]byte, n)
		_, _ = rand.NewChaCha8([32]byte{seed}).Read(b)
		return b
	}
	mp4 := func(seed byte, n int) []byte { return append([]byte("\x00\x00\x00\x18ftypmp42"), noise(seed, n)...) }
	const mb = 1 << 20
	for name, tc := range map[string]struct {
		kind    string
		files   [][]byte
		says    string // "" when it fits
		maxRead int64
	}{
		"videos over the limit":     {media.TypeMP4, [][]byte{mp4(1, 16*mb), mp4(2, 16*mb)}, "the file would be 32 MB; the limit is 25 MB", 0},
		"other files over it":       {media.TypeOctetStream, [][]byte{noise(1, 20*mb), noise(2, 20*mb), noise(3, 20*mb)}, "over 25 MB", 27 * mb},
		"text that packs to little": {media.TypeOctetStream, [][]byte{bytes.Repeat([]byte("one line\n"), 2*mb), bytes.Repeat([]byte("two lines\n"), 2*mb)}, "", 50 * mb},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSide(t, 1)
			var read atomic.Int64
			share := fileshare.NewService(fileshare.Deps{Library: s.Library, Files: countedFiles{s.Files, &read}, Blobs: s.Blobs,
				Settings: s.Store.Settings(), Clock: s.Clock, Key: slices.Repeat([]byte{1}, 64), TempDir: t.TempDir()})
			var refs []media.FileRef
			for i, b := range tc.files {
				refs = append(refs, s.Upload(string(rune('a'+i))+map[string]string{media.TypeMP4: ".mp4"}[tc.kind], tc.kind, b))
			}
			up, err := s.Library.Upload(ctx, s.owner, library.UploadArtifactInput{Title: "Big", Files: refs})
			if err != nil {
				t.Fatal(err)
			}
			read.Store(0)
			_, err = share.Export(ctx, s.owner, up.ArtifactID, fileshare.ExportFileInput{})
			if tc.says == "" && err != nil || tc.says != "" && (!kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), tc.says)) {
				t.Errorf("export: %v, want %q", err, tc.says)
			}
			if got := read.Load(); got > tc.maxRead {
				t.Errorf("read %d bytes, at most %d", got, tc.maxRead)
			}
		})
	}
}
