package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Deleting an artifact together with its copies, and what a copy made at the
// same moment does.

// deleteTries is how often DeleteWithCopies starts over because a copy was
// made while it removed the others.
const deleteTries = 5

// DeleteWithCopies removes every copy of the artifact that is still out
// there, then deletes it, and returns how many it removed. The artifact
// stays when a copy can't be removed.
func (s *Service) DeleteWithCopies(ctx context.Context, owner kernel.OwnerID, id string) (int, error) {
	ctx, endAction := s.closingAction(ctx, owner)
	defer endAction()
	// Without its original, the copies are the ones a plain delete left on purpose.
	if _, err := s.d.Artifacts.LatestVersion(ctx, owner, id); err != nil {
		return 0, err
	}
	var removed []sharingdomain.Sent
	for range deleteTries {
		sent, err := s.d.Store.ListActiveSent(ctx, owner, id)
		if err != nil {
			return len(removed), err
		}
		for i := range sent {
			if err := s.remove(ctx, &sent[i], library.ByPerson(owner)); err != nil {
				return len(removed), s.deleteCopyError(ctx, &sent[i], removed, err)
			}
			removed = append(removed, sent[i])
		}
		if deleted, err := s.d.Artifacts.DeleteUncopied(ctx, owner, id); err != nil || deleted {
			return len(removed), err
		}
	}
	return len(removed), s.deleteCopyError(ctx, nil, removed, kernel.Conflict("the artifact was not deleted: new copies of it keep being made").
		WithFix("wait a moment, then delete it again"))
}

// keepSent records a copy a source now holds; unasked also tells the owner
// that an agent published it. If the original was deleted while the copy was
// made, the copy goes too: that delete may have promised that none is left. So
// it does if an admin took the original down meanwhile, or the owner
// unpublished it while an agent published it.
func (s *Service) keepSent(ctx context.Context, sent *sharingdomain.Sent, source string, unasked bool) error {
	record := func(r Repo, rec *recorder) error {
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		if err := traceSent(ctx, r, sent, madeOf(sent), sent.CreatedAt); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, sent.CreatedAt)
	}
	why, gone := "the artifact was deleted", false
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		err := s.followHost(ctx, r, sent)
		if err != nil {
			return err
		}
		if err = r.HoldArtifact(ctx, sent.Owner, sent.ArtifactID); err != nil {
			return err
		}
		if gone, err = closedMeanwhile(ctx, r, sent, unasked); err != nil || gone {
			return err
		}
		if err := bornPaused(ctx, r, sent, s.d.Clock.Now()); err != nil {
			return err
		}
		if unasked {
			if err := rec.add(ctx, sent.Owner, eventlogdomain.EventCopyPublished, sent.ArtifactID, sent.ID, sent.CreatedAt); err != nil {
				return err
			}
		}
		return record(r, rec)
	})
	if gone {
		why = "the artifact was closed to other people"
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	// Recorded first, so a copy that can't be removed now stays listed.
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := s.followHost(ctx, r, sent); err != nil {
			return err
		}
		return record(r, rec)
	})
	if err != nil {
		return err
	}
	if err := s.remove(ctx, sent, madeOf(sent).by); err != nil {
		s.log.WarnContext(ctx, "removing a copy whose original was deleted or taken down meanwhile", "copy", sent.ID, "error", err)
		return kernel.Conflict("%s while its copy was made, and the copy on %s could not be removed", why, source).
			WithFix("remove the copy in Settings → Sharing")
	}
	return kernel.NotFound("%s while its copy was made, so the copy was removed", why)
}
