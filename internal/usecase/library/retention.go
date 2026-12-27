package library

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// Deletion and retention. Deleting an artifact removes its
// row at once (Delete); after DeleteGrace the sweep removes everything left
// of it: posts, attachments, questions, replies, reads, requests,
// notifications and its file uses, then the files nothing else uses. The
// owner's retention setting deletes archived artifacts after a while. Copies
// on share hosts are never touched by any of this.

// DeleteGrace is how long a deleted artifact's content stays.
const DeleteGrace = DeleteGraceDays * 24 * time.Hour

// sweepBatch bounds each query, so a sweep never holds the database long.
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

// ContentFiles is what a search of all of an owner's content found.
type ContentFiles struct {
	// Named has the artifacts whose content names each file. A file that was
	// looked for and not found is there with none.
	Named map[string][]string
	// Artifacts are the owner's artifacts when the search began, true for a
	// deleted one.
	Artifacts map[string]bool
}

// Retention stores the retention settings and purges deleted artifacts.
type Retention interface {
	// GetRetention is the owner's setting; 0 when never set.
	GetRetention(ctx context.Context, owner kernel.OwnerID) (int, error)
	SetRetention(ctx context.Context, owner kernel.OwnerID, days int, at time.Time) error
	// RetentionPolicies lists the owners who delete archived artifacts.
	RetentionPolicies(ctx context.Context) ([]RetentionPolicy, error)
	// ArchivedBefore lists the owner's artifacts archived (last changed) at
	// or before before, oldest first. One an agent archived counts from when
	// the owner saw it in Archived, and not before.
	ArchivedBefore(ctx context.Context, owner kernel.OwnerID, before time.Time, limit int) ([]string, error)
	// DueDeletions lists artifacts deleted at or before before, oldest first.
	DueDeletions(ctx context.Context, before time.Time, limit int) ([]DeletedRef, error)
	// FilesInContent looks for the files the deleted artifacts used in every
	// version and reply the owner has. It reads a lot, so call it outside a
	// transaction.
	FilesInContent(ctx context.Context, owner kernel.OwnerID, ids []string) (ContentFiles, error)
	// PurgeArtifact removes every row left of a deleted artifact and the
	// owner's records of files nothing else of theirs uses (no artifact, no
	// draft, no held copy, no content that names it: what content found and is
	// still there, and what was added since), and returns those files. It also
	// records them as pending deletions in the same transaction. A Conflict
	// means another change is using one of the files right now.
	PurgeArtifact(ctx context.Context, owner kernel.OwnerID, id string, content ContentFiles) ([]string, error)
	// PendingFiles lists files nobody has whose bytes still need deleting, in
	// the order of their hashes, starting after the hash after, at most limit.
	PendingFiles(ctx context.Context, after string, limit int) ([]string, error)
}

// Retention is how long the owner keeps archived artifacts.
func (s *Service) Retention(ctx context.Context, owner kernel.OwnerID) (RetentionSetting, error) {
	days, err := s.store.GetRetention(ctx, owner)
	if err != nil {
		return RetentionSetting{}, err
	}
	others, err := s.store.AgentsArchiveOthers(ctx, owner)
	return RetentionSetting{ArchivedDays: days, GraceDays: DeleteGraceDays, AgentsArchiveOthers: others}, err
}

// SetRetention sets how long archived artifacts are kept.
func (s *Service) SetRetention(ctx context.Context, owner kernel.OwnerID, days int) (RetentionSetting, error) {
	if err := librarydomain.CheckRetention(days); err != nil {
		return RetentionSetting{}, err
	}
	if err := s.store.SetRetention(ctx, owner, days, s.clock.Now()); err != nil {
		return RetentionSetting{}, err
	}
	return s.Retention(ctx, owner)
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
	ctx, end := tracework.Start(ctx, "job.sweep.library")
	defer end()
	var res SweepResult
	var expireErr, purgeErr error
	res.Expired, expireErr = s.expireArchived(ctx)
	pendingErr := s.retryPending(ctx)
	res.Purged, purgeErr = s.purgeDue(ctx)
	return res, errors.Join(expireErr, pendingErr, purgeErr)
}

func (s *Service) expireArchived(ctx context.Context) (int, error) {
	policies, err := s.store.RetentionPolicies(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	now := s.clock.Now()
	for _, p := range policies {
		before := now.Add(-time.Duration(p.ArchivedDays) * 24 * time.Hour)
		ids, err := s.store.ArchivedBefore(ctx, p.Owner, before, sweepBatch)
		if err != nil {
			return n, errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			// Deleted meanwhile, unarchived or archived again: nothing to do.
			deleted, err := s.deleteIfArchivedBefore(ctx, p.Owner, id, before)
			if ctx.Err() != nil {
				return n, errors.Join(append(errs, err)...)
			}
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				s.log.WarnContext(ctx, "deleting an archived artifact failed", "artifact", id, "error", err)
				errs = append(errs, fmt.Errorf("delete %s: %w", id, err))
				continue
			}
			if deleted {
				n++
			}
		}
	}
	return n, errors.Join(errs...)
}

// purgeDue purges what is due. An artifact that can't be purged is logged and
// tried again by the next sweep; the others go on.
func (s *Service) purgeDue(ctx context.Context) (int, error) {
	before := s.clock.Now().Add(-DeleteGrace)
	due, err := s.store.DueDeletions(ctx, before, sweepBatch)
	if err != nil {
		return 0, err
	}
	content, errs := s.filesInContent(ctx, due)
	purged := 0
	var unused []string
	for _, d := range due {
		found, ok := content[d.Owner]
		if !ok {
			continue
		}
		done, files, err := s.purge(ctx, d, before, found)
		unused = append(unused, files...)
		if done {
			purged++
		}
		if ctx.Err() != nil {
			return purged, errors.Join(append(errs, err)...)
		}
		if err != nil {
			s.log.WarnContext(ctx, "purging a deleted artifact failed", "artifact", d.ArtifactID, "error", err)
			errs = append(errs, fmt.Errorf("purge %s: %w", d.ArtifactID, err))
		}
	}
	// Together, as one search for uses that are left serves all of them.
	if _, err := s.dropPending(ctx, unused); err != nil {
		errs = append(errs, err)
	}
	return purged, errors.Join(errs...)
}

// purge purges one artifact, unless its owner brought it back or one of its
// files is being used again, and returns the files whose bytes can go.
func (s *Service) purge(ctx context.Context, d DeletedRef, before time.Time, content ContentFiles) (done bool, unused []string, err error) {
	err = s.store.InTx(ctx, func(r Repo) error {
		var err error
		// The owner may have brought it back since the list was read.
		if done, err = r.ClaimPurge(ctx, d.Owner, d.ArtifactID, before); err != nil || !done {
			return err
		}
		unused, err = r.PurgeArtifact(ctx, d.Owner, d.ArtifactID, content)
		return err
	})
	if kernel.Is(err, kernel.KindConflict) {
		s.log.DebugContext(ctx, "purge put off", "artifact", d.ArtifactID, "error", err)
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return done, unused, nil
}

// filesInContent is Retention.FilesInContent for each owner with something
// due. An owner whose content can't be searched is left out.
func (s *Service) filesInContent(ctx context.Context, due []DeletedRef) (map[kernel.OwnerID]ContentFiles, []error) {
	ids := map[kernel.OwnerID][]string{}
	for _, d := range due {
		ids[d.Owner] = append(ids[d.Owner], d.ArtifactID)
	}
	var errs []error
	out := make(map[kernel.OwnerID]ContentFiles, len(ids))
	for owner, list := range ids {
		found, err := s.store.FilesInContent(ctx, owner, list)
		if err != nil {
			s.log.WarnContext(ctx, "searching an account's content before a purge failed", "account", owner, "error", err)
			errs = append(errs, err)
			continue
		}
		out[owner] = found
	}
	return out, errs
}

// retryPending deletes the pending files batch by batch until one fails. The
// next sweep goes on after the last file tried, so files that keep failing
// never keep the others waiting, and starts again from the first at the end.
func (s *Service) retryPending(ctx context.Context) error {
	after, _ := s.pendingAfter.Load().(string)
	defer func() { s.pendingAfter.Store(after) }()
	wrapped := after == ""
	for ctx.Err() == nil {
		shas, err := s.store.PendingFiles(ctx, after, sweepBatch)
		if err != nil {
			return err
		}
		if len(shas) == 0 {
			after = ""
			if wrapped {
				return nil
			}
			wrapped = true
			continue
		}
		if after, err = s.dropPending(ctx, shas); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// dropPending continues after one timeout so a single bad file cannot block
// the batch. A second timeout stops it; unconfirmed marks stay pending. last
// is the last file it tried, or of all when the search for their uses failed.
func (s *Service) dropPending(ctx context.Context, shas []string) (last string, err error) {
	const timeoutLimit = 2
	timeouts, tried := 0, 0
	var errs []error
	searchErr := s.files.DropEach(ctx, shas, func(sha string, err error) bool {
		last = sha
		tried++
		if err != nil {
			s.log.WarnContext(ctx, "pending file deletion failed", "sha256", sha, "error", err)
			errs = append(errs, fmt.Errorf("delete %s: %w", sha, err))
		}
		if errors.Is(err, context.DeadlineExceeded) {
			timeouts++
		}
		return timeouts < timeoutLimit
	})
	if searchErr != nil {
		last = shas[len(shas)-1]
		s.log.WarnContext(ctx, "the search before deleting files failed, so they wait", "files", len(shas)-tried, "error", searchErr)
		errs = append(errs, fmt.Errorf("look for uses of %d files: %w", len(shas)-tried, searchErr))
	}
	return last, errors.Join(errs...)
}
