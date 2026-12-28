package files

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// unfinishedRoom is how much an account may have in uploads that were started
// and never finished, beside its storage limit: two of the largest videos, so
// that a small limit never stops several uploads at once.
const unfinishedRoom = 1 << 30

// maxOpenGrants is how many uploads an account may have that were handed out in
// the last day and not used up. Ten agents that each try a post with the most
// files (100) twenty times stay within it.
const maxOpenGrants = 20_000

// personsGrants is how many more a person may have, so that an agent that
// starts uploads without end never stops the person's own.
const personsGrants = 1_000

// allowUploads refuses new uploads of fresh, add bytes together, that the
// account has no room for. The caller holds the owner's quota lock until the
// grants are stored.
func (s *Service) allowUploads(ctx context.Context, owner kernel.OwnerID, sessionID string, fresh []media.FileRef, add int64) error {
	if s.quota != nil {
		if err := s.quota.AllowBytes(ctx, owner, add); err != nil {
			return err
		}
		if err := s.allowUnfinished(ctx, owner, fresh, add); err != nil {
			return err
		}
	}
	limit := maxOpenGrants
	if sessionID == "" {
		limit += personsGrants
	}
	return s.allowGrants(ctx, owner, limit, len(fresh))
}

// allowGrants refuses n more grants over limit, and says when enough of
// the older ones are over.
func (s *Service) allowGrants(ctx context.Context, owner kernel.OwnerID, limit, n int) error {
	now := s.clock.Now()
	at, err := s.repo.UploadGrantTime(ctx, owner, now.Add(-UploadGrantTTL), limit-n)
	if err != nil || at.IsZero() {
		return err
	}
	// A grant still counts at the very end of its time.
	wait := at.Add(UploadGrantTTL + time.Millisecond).Sub(now)
	refused := kernel.RateLimited(wait)
	refused.Msg = "too many uploads of this account were started and never finished"
	return refused.WithFix("try again in %s", inWords(wait.Truncate(time.Second)))
}

// inWords is d in whole minutes, or from an hour on in whole hours, rounded up.
func inWords(d time.Duration) string {
	unit, name := time.Minute, "minute"
	if d > time.Hour-time.Minute {
		unit, name = time.Hour, "hour"
	}
	n := max(1, int((d+unit-1)/unit))
	if n > 1 {
		name += "s"
	}
	return fmt.Sprintf("%d %s", n, name)
}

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
