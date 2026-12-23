package library

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Deletion and retention. Deleting an artifact removes its
// row at once (Delete); after DeleteGrace the sweep removes everything left
// of it: posts, attachments, questions, replies, reads, requests,
// notifications and its file uses, then the files nothing else uses. The
// owner's retention setting deletes archived artifacts after a while. Copies
// on share hosts are never touched by any of this.

// DeleteGrace is how long a deleted artifact's content stays.
const DeleteGrace = DeleteGraceDays * 24 * time.Hour

// sweepBatch bounds the work one sweep does per step, so a sweep never
// holds the database long; the next sweep continues.
const sweepBatch = 100

// RetentionPolicy is one owner's retention setting.
type RetentionPolicy struct {
	Owner        kernel.OwnerID
	ArchivedDays int
}

// DeletedRef names a deleted artifact waiting for its purge.
type DeletedRef struct {
	Owner      kernel.OwnerID
	ArtifactID string
}

// Retention stores the retention settings and purges deleted artifacts.
type Retention interface {
	// GetRetention is the owner's setting; 0 when never set.
	GetRetention(ctx context.Context, owner kernel.OwnerID) (int, error)
	SetRetention(ctx context.Context, owner kernel.OwnerID, days int, at time.Time) error
	// RetentionPolicies lists the owners who delete archived artifacts.
	RetentionPolicies(ctx context.Context) ([]RetentionPolicy, error)
	// ArchivedBefore lists the owner's artifacts archived (last changed) at
	// or before before, oldest first.
	ArchivedBefore(ctx context.Context, owner kernel.OwnerID, before time.Time, limit int) ([]string, error)
	// DueDeletions lists artifacts deleted at or before before, oldest first.
	DueDeletions(ctx context.Context, before time.Time, limit int) ([]DeletedRef, error)
	// FilesInContent looks for the files the deleted artifacts used in every
	// version and reply the owner has: for each file, the artifacts that name
	// it. It reads a lot, so call it outside a transaction.
	FilesInContent(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string][]string, error)
	// PurgeArtifact removes every row left of a deleted artifact and the
	// owner's records of files nothing else of theirs uses (no artifact, no
	// draft, no held copy, nothing in named that is still there), and returns
	// those files. It also records them as pending deletions in the same
	// transaction. A Conflict means another change is using one of the files
	// right now.
	PurgeArtifact(ctx context.Context, owner kernel.OwnerID, id string, named map[string][]string) ([]string, error)
	// PendingFiles lists files whose bytes still need deleting, oldest key
	// first, at most limit.
	PendingFiles(ctx context.Context, limit int) ([]string, error)
	// ClearPendingFiles forgets files whose deletion storage accepted.
	ClearPendingFiles(ctx context.Context, sha256s []string) error
}

// Retention is how long the owner keeps archived artifacts.
func (s *Service) Retention(ctx context.Context, owner kernel.OwnerID) (RetentionSetting, error) {
	days, err := s.store.GetRetention(ctx, owner)
	return RetentionSetting{ArchivedDays: days, GraceDays: DeleteGraceDays}, err
}

// SetRetention sets how long archived artifacts are kept.
func (s *Service) SetRetention(ctx context.Context, owner kernel.OwnerID, days int) (RetentionSetting, error) {
	if err := librarydomain.CheckRetention(days); err != nil {
		return RetentionSetting{}, err
	}
	if err := s.store.SetRetention(ctx, owner, days, s.clock.Now()); err != nil {
		return RetentionSetting{}, err
	}
	return RetentionSetting{ArchivedDays: days, GraceDays: DeleteGraceDays}, nil
}

// SweepResult is what one sweep did.
type SweepResult struct {
	Expired int // archived artifacts deleted by retention
	Purged  int // deleted artifacts removed for good
}

// Sweep deletes archived artifacts past their owner's retention, then
// purges artifacts deleted more than DeleteGrace ago, at most sweepBatch of
// each. The server runs it every hour.
func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var res SweepResult
	expired, err := s.expireArchived(ctx)
	res.Expired = expired
	if err != nil {
		return res, err
	}
	pendingErr := s.retryPending(ctx)
	res.Purged, err = s.purgeDue(ctx)
	return res, errors.Join(pendingErr, err)
}

func (s *Service) expireArchived(ctx context.Context) (int, error) {
	policies, err := s.store.RetentionPolicies(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	now := s.clock.Now()
	for _, p := range policies {
		ids, err := s.store.ArchivedBefore(ctx, p.Owner, now.Add(-time.Duration(p.ArchivedDays)*24*time.Hour), sweepBatch)
		if err != nil {
			return n, err
		}
		for _, id := range ids {
			// Deleted meanwhile, or unarchived: nothing to do.
			if err := s.deleteIfArchived(ctx, p.Owner, id); err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

func (s *Service) purgeDue(ctx context.Context) (int, error) {
	before := s.clock.Now().Add(-DeleteGrace)
	due, err := s.store.DueDeletions(ctx, before, sweepBatch)
	if err != nil {
		return 0, err
	}
	named, err := s.filesInContent(ctx, due)
	if err != nil {
		return 0, err
	}
	purged := 0
	var dropErrs []error
	for _, d := range due {
		var unused []string
		claimed := false
		err := s.store.InTx(ctx, func(r Repo) error {
			// The owner may have brought it back since the list was read.
			due, err := r.ClaimPurge(ctx, d.Owner, d.ArtifactID, before)
			if err != nil || !due {
				return err
			}
			claimed = true
			unused, err = r.PurgeArtifact(ctx, d.Owner, d.ArtifactID, named[d.Owner])
			return err
		})
		if kernel.Is(err, kernel.KindConflict) {
			// One of its files is being used again: the next sweep decides.
			s.log.Debug("purge put off", "artifact", d.ArtifactID, "error", err)
			continue
		}
		if err == nil && claimed {
			purged++
		}
		if err != nil {
			return purged, errors.Join(append(dropErrs, err)...)
		}
		if err := s.dropPending(ctx, unused); err != nil {
			dropErrs = append(dropErrs, err)
		}
	}
	return purged, errors.Join(dropErrs...)
}

// filesInContent is Retention.FilesInContent for each owner with something due.
func (s *Service) filesInContent(ctx context.Context, due []DeletedRef) (map[kernel.OwnerID]map[string][]string, error) {
	ids := map[kernel.OwnerID][]string{}
	for _, d := range due {
		ids[d.Owner] = append(ids[d.Owner], d.ArtifactID)
	}
	out := make(map[kernel.OwnerID]map[string][]string, len(ids))
	for owner, list := range ids {
		named, err := s.store.FilesInContent(ctx, owner, list)
		if err != nil {
			return nil, err
		}
		out[owner] = named
	}
	return out, nil
}

// retryPending deletes files a previous purge could not delete from storage.
func (s *Service) retryPending(ctx context.Context) error {
	shas, err := s.store.PendingFiles(ctx, sweepBatch)
	if err != nil || len(shas) == 0 {
		return err
	}
	return s.dropPending(ctx, shas)
}

// dropPending deletes the bytes of files recorded as pending garbage one at
// a time and clears each record only once storage accepted that deletion, so
// a persistently failing file never blocks the others.
func (s *Service) dropPending(ctx context.Context, shas []string) error {
	var errs []error
	for _, sha := range shas {
		if err := s.files.DropUnused(ctx, []string{sha}); err != nil {
			s.log.Warn("pending file deletion failed", "sha256", sha, "error", err)
			errs = append(errs, fmt.Errorf("delete %s: %w", sha, err))
			continue
		}
		if err := s.store.ClearPendingFiles(ctx, []string{sha}); err != nil {
			s.log.Warn("clearing a pending file deletion failed", "sha256", sha, "error", err)
			errs = append(errs, fmt.Errorf("clear %s: %w", sha, err))
		}
	}
	return errors.Join(errs...)
}
