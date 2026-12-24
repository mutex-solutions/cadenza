package sharing

import (
	"context"
	"errors"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
			if err := s.remove(ctx, &sent[i]); err != nil {
				return len(removed), s.deleteCopyError(ctx, &sent[i], removed, err)
			}
			removed = append(removed, sent[i])
		}
		if deleted, err := s.d.Artifacts.DeleteUncopied(ctx, owner, id); err != nil || deleted {
			return len(removed), err
		}
	}
	return len(removed), kernel.Conflict("the artifact was not deleted: new copies of it keep being made").
		WithFix("wait a moment, then delete it again")
}

func (s *Service) deleteCopyError(ctx context.Context, failed *sharingdomain.Sent, removed []sharingdomain.Sent, cause error) error {
	var original *kernel.Error
	if !errors.As(cause, &original) || original.Kind == kernel.KindInternal || errors.Is(cause, context.Canceled) {
		return cause
	}
	source := s.deleteCopySource(ctx, failed)
	progress := s.removedCopiesText(ctx, removed)
	problem := *original
	// A host or a network error can include a raw request address in either field.
	problem.Msg = "Could not remove the copy on " + source + ". The artifact was not deleted." + progress
	problem.Fix = "check " + source + " in Settings → Sharing, then try again"
	if problem.Kind == kernel.KindUnavailable {
		problem.Msg = "Could not reach " + source + ". The artifact was not deleted." + progress
		problem.Fix = "try again when " + source + " answers"
	}
	problem.Err = nil
	return &problem
}

func (s *Service) removedCopiesText(ctx context.Context, removed []sharingdomain.Sent) string {
	if len(removed) == 0 {
		return ""
	}
	copies := make([]string, 0, len(removed))
	for i := range removed {
		sent := &removed[i]
		label := "the public link"
		if sent.Audience != sharingdomain.AudiencePublic {
			label = "the copy sent to " + sent.To
		}
		copies = append(copies, label+" on "+s.deleteCopySource(ctx, sent))
	}
	return " Already removed: " + strings.Join(copies, "; ") + "."
}

func (s *Service) deleteCopySource(ctx context.Context, sent *sharingdomain.Sent) string {
	if sent.HostID == "" {
		return "this server"
	}
	host, err := s.d.Store.GetShareHost(ctx, sent.Owner, sent.HostID)
	if err == nil {
		return "“" + host.Name + "”"
	}
	if !kernel.Is(err, kernel.KindNotFound) {
		s.log.Warn("reading the name of a copy's source", "copy", sent.ID, "error", err)
	}
	return "its source"
}

// keepSent records a copy a source now holds; ownWork also tells the owner
// that an agent published it. If the original was deleted while the copy was
// made, the copy goes too: that delete may have promised that none is left.
func (s *Service) keepSent(ctx context.Context, sent *sharingdomain.Sent, source string, ownWork bool) error {
	record := func(r Repo, rec *recorder) error {
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, sent.CreatedAt)
	}
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.HoldArtifact(ctx, sent.Owner, sent.ArtifactID); err != nil {
			return err
		}
		if ownWork {
			if err := rec.add(ctx, sent.Owner, eventlogdomain.EventCopyPublished, sent.ArtifactID, sent.ID, sent.CreatedAt); err != nil {
				return err
			}
		}
		return record(r, rec)
	})
	if !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	// Recorded first, so a copy that can't be removed now stays listed.
	if err := s.tx(ctx, record); err != nil {
		return err
	}
	if err := s.remove(ctx, sent); err != nil {
		s.log.Warn("removing a copy whose original was deleted meanwhile", "copy", sent.ID, "error", err)
		return kernel.Conflict("the artifact was deleted while its copy was made, and the copy on %s could not be removed", source).
			WithFix("remove the copy in Settings → Sharing")
	}
	return kernel.NotFound("the artifact was deleted while its copy was made, so the copy was removed")
}
