package diskblob

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// ReadBlob opens a stored file's bytes, for packing a .cadenza file.
func (s *Store) ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error) {
	_, endSpan := tracework.Start(ctx, "storage.open")
	defer endSpan()
	if !media.ValidSHA256(sha256) {
		return nil, kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	f, err := os.Open(s.path(sha256))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, kernel.NotFound("file %s is not stored", sha256)
	}
	if err != nil {
		e := kernel.Unavailable("diskblob: opening file failed")
		e.Err = err
		return nil, e
	}
	return f, nil
}

// WriteBlob stores bytes from an opened .cadenza file. Like an upload, they
// are kept only when their size and SHA-256 are the ones given.
func (s *Store) WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error {
	ctx, endSpan := tracework.Start(ctx, "storage.write")
	defer endSpan()
	if !media.ValidSHA256(sha256) {
		return kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	if _, msg := s.store(ctx, r, sha256, size, ""); msg != "" {
		return kernel.Invalid("storing %s: %s", sha256, msg)
	}
	return nil
}
