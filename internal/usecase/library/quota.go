// The account's artifact limit. A note that was begun and is no artifact yet
// holds a place, as it will be one: everything new counts those notes too.

package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (s *Service) limits(owner kernel.OwnerID) kernel.AccountLimits {
	if s.quota == nil {
		return kernel.DefaultLimits(false)
	}
	return s.quota.Limits(owner)
}

// checkQuota refuses a new artifact or note over the account's limit. The
// caller holds the account's lock, so that the count stays true until it adds.
func (s *Service) checkQuota(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	return s.underLimit(ctx, owner, r.CountThreadsAndDrafts)
}

// checkPlace refuses to make a draft an artifact when the artifacts alone fill
// the limit. A note that was begun within the limit has its place; one that
// was only rescued (startDraft), or begun before the limit went down, may not.
func (s *Service) checkPlace(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	return s.underLimit(ctx, owner, r.CountThreads)
}

func (s *Service) underLimit(ctx context.Context, owner kernel.OwnerID, count func(context.Context, kernel.OwnerID) (int64, error)) error {
	limit := s.limits(owner).MaxArtifacts
	if limit <= 0 {
		return nil
	}
	n, err := count(ctx, owner)
	if err != nil || n < limit {
		return err
	}
	return kernel.Forbidden("artifact limit reached: %s", kernel.ArtifactUsage(n, limit)).
		WithFix("delete artifacts you no longer need, then try again")
}

// RoomForArtifact refuses a new artifact over the account's limit before its
// files are recorded: a refused one must not use up storage. What adds the
// artifact checks again under the account's lock.
func (s *Service) RoomForArtifact(ctx context.Context, owner kernel.OwnerID) error {
	return s.checkQuota(ctx, s.store, owner)
}

// roomUnlessMade is RoomForArtifact for a call that may be repeated: made
// looks up what an earlier try of it made, and any answer but NotFound lets
// the call go on, to return that. It looks after the count, so a try that took
// the last place meanwhile is found.
func (s *Service) roomUnlessMade(ctx context.Context, owner kernel.OwnerID, made func() error) error {
	err := s.RoomForArtifact(ctx, owner)
	if kernel.Is(err, kernel.KindForbidden) && !kernel.Is(made(), kernel.KindNotFound) {
		return nil
	}
	return err
}

// uploadedBefore is NotFound when no upload was made with this retry id.
func uploadedBefore(ctx context.Context, r Repo, owner kernel.OwnerID, retryID string) error {
	if retryID == "" {
		return kernel.NotFound("the upload has no retry id")
	}
	_, err := r.GetPostByRetry(ctx, owner, "", ownerRetryKey(owner, retryID))
	return err
}
