package diskblob

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Open reads a stored file's bytes (account export).
func (s *Store) Open(_ context.Context, sha256 string) (io.ReadCloser, error) {
	if !media.ValidSHA256(sha256) {
		return nil, kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	f, err := os.Open(s.path(sha256))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, kernel.NotFound("file %s is not stored", sha256)
	}
	if err != nil {
		e := kernel.Unavailable("diskblob: reading file failed")
		e.Err = err
		return nil, e
	}
	return f, nil
}

// Put stores bytes that must hash to sha256 and be size long (account
// import), the same checks as an upload through a signed link.
func (s *Store) Put(_ context.Context, sha256 string, size int64, r io.Reader) error {
	if !media.ValidSHA256(sha256) {
		return kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	if size > s.maxBytes {
		return kernel.Invalid("file %s is larger than this server accepts", sha256)
	}
	switch status, msg := s.store(io.LimitReader(r, size+1), sha256, size); {
	case status == http.StatusOK:
		return nil
	case status >= 500:
		return kernel.Unavailable("diskblob: %s", msg)
	default:
		return kernel.Invalid("file %s: %s", sha256, msg)
	}
}
