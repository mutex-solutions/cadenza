package files

// Uploads that were handed out and never confirmed: their bytes belong to no
// one, and the grant is the only record of them.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// expireBatch is how many expired uploads are read at once.
const expireBatch = 100

// ExpireUploads ends grants older than UploadGrantTTL and notes their files
// for deletion; the next DropUnused of them deletes the bytes unless someone
// holds the file. A grant whose spare key can't be deleted stays for the next
// call.
func (s *Service) ExpireUploads(ctx context.Context) error {
	before := s.clock.Now().Add(-UploadGrantTTL)
	for {
		ups, err := s.repo.ExpiredUploads(ctx, before, expireBatch)
		if err != nil {
			return err
		}
		var errs []error
		for _, up := range ups {
			if err := s.expireUpload(ctx, up); err != nil {
				errs = append(errs, fmt.Errorf("expire the upload of %s: %w", up.SHA256, err))
			}
		}
		if len(ups) < expireBatch || len(errs) > 0 {
			return errors.Join(errs...)
		}
	}
}

// expireUpload notes the file before it drops the grant, so stopping halfway
// never loses track of the bytes. A grant renewed meanwhile has another
// upload id and stays.
func (s *Service) expireUpload(ctx context.Context, up ExpiredUpload) error {
	defer s.dropper.Lock(up.SHA256)()
	if err := s.deleteStaged(ctx, up.UploadID); err != nil {
		return err
	}
	if err := s.repo.AddPendingFile(ctx, up.SHA256); err != nil {
		return err
	}
	return s.repo.ConsumeUploadGrant(ctx, up.Owner, up.SHA256, up.UploadID)
}

// dropReplacedUpload deletes what an earlier grant for the same file put at
// its spare key: the new grant replaces the only record of that key.
func (s *Service) dropReplacedUpload(ctx context.Context, owner kernel.OwnerID, sha256 string) error {
	if s.blobs.VerifiesHash() {
		return nil
	}
	old, err := s.repo.UploadGrant(ctx, owner, sha256, time.Time{})
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.deleteStaged(ctx, old.UploadID); err != nil {
		return kernel.Unavailable("file storage is not reachable").WithFix("check the server's storage settings")
	}
	return nil
}

// deleteStaged removes uploadID's spare key on a store that uses them.
func (s *Service) deleteStaged(ctx context.Context, uploadID string) error {
	u, ok := s.blobs.(UncheckedStore)
	if !ok || s.blobs.VerifiesHash() || uploadID == "" {
		return nil
	}
	return u.DeleteStaged(ctx, uploadID)
}
