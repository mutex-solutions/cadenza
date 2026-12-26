package files

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// unfinishedRoom is how much an account may have in uploads that were started
// and never finished, beside its storage limit: two of the largest videos, so
// that a small limit never stops several uploads at once.
const unfinishedRoom = 1 << 30

// allowUnfinished refuses new uploads when the account has too many that were
// never finished in the last day. Their bytes may be stored, but count to the
// storage limit only once they are finished. An upload asked for again is the
// same file, so it adds nothing. Calls at the same moment may pass together:
// each of them is within AllowBytes.
func (s *Service) allowUnfinished(ctx context.Context, owner kernel.OwnerID, fresh []media.FileRef, add int64) error {
	limit := s.quota.StorageLimit(owner)
	if limit <= 0 {
		return nil
	}
	since := s.clock.Now().Add(-UploadGrantTTL)
	open, err := s.repo.UnfinishedBytes(ctx, owner, since)
	if err != nil || open+add <= limit+unfinishedRoom {
		return err
	}
	for _, ref := range fresh {
		grants, err := s.repo.UploadGrants(ctx, owner, ref.SHA256, since)
		if err != nil {
			return err
		}
		if len(grants) > 0 {
			add -= ref.Size
		}
	}
	if add <= 0 || open+add <= limit+unfinishedRoom {
		return nil
	}
	return kernel.Forbidden("too many uploads of this account were started and never finished today").
		WithFix("finish them, or try again tomorrow")
}
