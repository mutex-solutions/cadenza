package files

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// unfinishedRoom is how much an account may have in uploads that were started
// and never finished, beside its storage limit: two of the largest videos, so
// that a small limit never stops several uploads at once.
const unfinishedRoom = 1 << 30

// allowUnfinished refuses new uploads when the account has too many that were
// never finished in the last day. Their bytes may be stored, but count to the
// storage limit only once they are finished. An upload asked for again writes
// over the first, so it adds only what it is larger. A store that can't check
// hashes may keep each upload under a key of its own (presignPut): there every
// one counts, for files already stored too, so the answer doesn't tell which
// files are. The caller holds the owner's quota lock until the grants are stored.
func (s *Service) allowUnfinished(ctx context.Context, owner kernel.OwnerID, fresh []media.FileRef, add int64) error {
	limit := s.quota.StorageLimit(owner)
	if limit <= 0 {
		return nil
	}
	since, sameKey := s.clock.Now().Add(-UploadGrantTTL), s.blobs.VerifiesHash()
	count := s.repo.GrantedBytes
	if sameKey {
		count = s.repo.UnfinishedBytes
	}
	open, err := count(ctx, owner, since)
	if err != nil || open+add <= limit+unfinishedRoom {
		return err
	}
	if sameKey {
		if add, err = s.growth(ctx, owner, fresh, since); err != nil {
			return err
		}
	}
	if add == 0 || open+add <= limit+unfinishedRoom {
		return nil
	}
	return kernel.Forbidden("too many uploads of this account were started and never finished today").
		WithFix("finish them, or try again tomorrow")
}

// growth is how much larger refs are than what the owner was handed for the
// same files since.
func (s *Service) growth(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, since time.Time) (int64, error) {
	var n int64
	for _, ref := range refs {
		grants, err := s.repo.UploadGrants(ctx, owner, ref.SHA256, since)
		if err != nil {
			return 0, err
		}
		var before int64
		for _, g := range grants {
			before = max(before, g.Size)
		}
		n += max(0, ref.Size-before)
	}
	return n, nil
}
