package files

import (
	"context"
	"io"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Open opens the bytes of a file the owner has; the caller closes it.
func (s *Service) Open(ctx context.Context, owner kernel.OwnerID, sha256 string) (io.ReadCloser, error) {
	if !media.ValidSHA256(sha256) {
		return nil, kernel.Invalid("bad sha256")
	}
	rec, err := s.repo.GetFile(ctx, owner, sha256)
	if err != nil {
		return nil, err
	}
	return s.blobs.ReadBlob(ctx, rec.SHA256)
}
