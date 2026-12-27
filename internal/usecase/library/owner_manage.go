package library

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Renaming, unpublishing and deleting the owner's own artifacts. Each
// is one transaction with its event.

// Rename gives one of the owner's artifacts a new title. Search finds it by
// the new title only: both engines' indexes follow the title column.
func (s *Service) Rename(ctx context.Context, owner kernel.OwnerID, id, title string) error {
	return s.ownerChange(ctx, owner, id, eventlogdomain.EventArtifactRenamed, func(t *Thread, now time.Time) (bool, error) {
		return true, t.Rename(title, now)
	})
}

// SetPublished takes one of the owner's artifacts back (on false): agents
// see nothing of it, grants and rules included, until it is published
// again (on true) as it was. Doing what is already done changes nothing.
func (s *Service) SetPublished(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	kind := eventlogdomain.EventArtifactUnpublished
	if on {
		kind = eventlogdomain.EventArtifactPublished
	}
	return s.ownerChange(ctx, owner, id, kind, func(t *Thread, now time.Time) (bool, error) {
		return t.SetPublished(on, now)
	})
}

// changeAction is what the trace calls each change ownerChange makes.
var changeAction = map[string]string{
	eventlogdomain.EventArtifactRenamed:     librarydomain.TraceRenamed,
	eventlogdomain.EventArtifactUnpublished: librarydomain.TraceUnpublished,
	eventlogdomain.EventArtifactPublished:   librarydomain.TracePublished,
}

// ownerChange runs one change the owner makes to a thread in a
// transaction: load it under its row lock, apply change, save it and record
// an event of kind.
// A change that reports nothing changed saves and records nothing.
func (s *Service) ownerChange(ctx context.Context, owner kernel.OwnerID, id, kind string,
	change func(t *Thread, now time.Time) (bool, error)) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		oldTitle := t.Title
		changed, err := change(t, now)
		if err != nil || !changed {
			return err
		}
		if err := r.UpdateThread(ctx, t); err != nil {
			return err
		}
		if t.Kind == librarydomain.KindCanvas && t.Title != oldTitle {
			if err := renameDraft(ctx, r, rec, t, oldTitle, now); err != nil {
				return err
			}
		}
		if _, err = rec.add(ctx, ownerEvent(owner, kind, t, t.ID, now)); err != nil {
			return err
		}
		return rec.trace(ctx, t.did(ByPerson(owner), changeAction[kind], now))
	})
}

// A matching title follows the canvas, and so does a canvas that saves itself
// and is named by its text: the next version would undo the name. Read again under the draft lock:
// an editor may have saved or discarded it since we found its id.
func renameDraft(ctx context.Context, r Repo, rec *recorder, t *Thread, oldTitle string, now time.Time) error {
	d, err := r.ArtifactDraft(ctx, t.Owner, t.ID)
	if err == nil {
		d, err = r.GetDraftForUpdate(ctx, t.Owner, d.ID)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil || d.ArtifactID != t.ID {
		return err
	}
	if named := strings.TrimSpace(d.Title) != ""; !librarydomain.DraftFollowsRename(textform.Compose(d.Title), textform.Compose(oldTitle)) && (named || !d.Live) {
		return nil
	}
	atRest := d.Live && !d.Dirty()
	d.Title, d.UpdatedAt = t.Title, now
	if err := r.UpdateDraft(ctx, d); err != nil {
		return err
	}
	if atRest {
		// The canvas has the name already: nothing waits to become a version.
		if err := r.MarkDraftKept(ctx, d); err != nil {
			return err
		}
	}
	_, err = rec.add(ctx, draftEvent(d, t.ID, now))
	return err
}

// Delete deletes an artifact, the owner's or an agent's: its row goes,
// so it is gone from every read at once, and its grants, rule, open
// requests, stars and draft go in the same transaction, so nothing opens it
// again. Its posts and files stay until the sweep removes them after
// DeleteGrace, starting from the deleted list RemoveArtifact
// records; until then Restore brings it back.
func (s *Service) Delete(ctx context.Context, owner kernel.OwnerID, id string) error {
	_, err := s.remove(ctx, owner, id, ByPerson(owner), func(Repo, *Thread) (bool, error) { return true, nil })
	return err
}

// DeleteUncopied is Delete unless a copy of the artifact is still out there,
// and reports whether it deleted. A copy is recorded under the lock this
// holds, and only while its artifact exists, so none can appear afterwards.
func (s *Service) DeleteUncopied(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	return s.remove(ctx, owner, id, ByPerson(owner), func(r Repo, _ *Thread) (bool, error) {
		copied, err := r.HasActiveCopies(ctx, owner, id)
		return !copied, err
	})
}

// deleteIfArchivedBefore is Delete for retention: only if the artifact is
// archived, and last changed at or before before, when the transaction reads
// it. It reports whether it deleted.
func (s *Service) deleteIfArchivedBefore(ctx context.Context, owner kernel.OwnerID, id string, before time.Time) (bool, error) {
	return s.remove(ctx, owner, id, TraceActor{Kind: librarydomain.ActorServer}, func(_ Repo, t *Thread) (bool, error) {
		return t.Archived() && !t.UpdatedAt.After(before), nil
	})
}

// remove deletes the artifact if ok says so of it as read in the
// transaction, and reports whether it did.
func (s *Service) remove(ctx context.Context, owner kernel.OwnerID, id string, by TraceActor,
	ok func(Repo, *Thread) (bool, error)) (removed bool, err error) {
	now := s.clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		if removed, err = ok(r, t); err != nil || !removed {
			return err
		}
		if err := r.RemoveArtifact(ctx, t, now); err != nil {
			return err
		}
		if err := r.RemoveStars(ctx, t.ID); err != nil {
			return err
		}
		if err := s.removeArtifactDraft(ctx, r, rec, t, now); err != nil {
			return err
		}
		ended, err := r.EndArtifactAccess(ctx, owner, t.ID)
		if err != nil {
			return err
		}
		for _, e := range ended {
			if _, err := rec.add(ctx, eventlogdomain.Event{Owner: owner, Kind: e.Kind, ThreadID: t.ID, RefID: e.RefID, At: now}); err != nil {
				return err
			}
		}
		if _, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventArtifactDeleted, t, t.ID, now)); err != nil {
			return err
		}
		// After the event, which also tells the people it closes for.
		if err := endAttached(ctx, r, rec, t, by, now); err != nil {
			return err
		}
		members := MemberAccess{Owner: owner, ArtifactID: t.ID}
		if err := members.EndRequests(ctx, r, rec.batch, now); err != nil {
			return err
		}
		if err := r.EndSharing(ctx, owner, t.ID, now); err != nil {
			return err
		}
		return rec.trace(ctx, t.did(by, librarydomain.TraceDeleted, now))
	})
	return removed && err == nil, err
}

// removeArtifactDraft removes the draft of a canvas being deleted, if any.
func (s *Service) removeArtifactDraft(ctx context.Context, r Repo, rec *recorder, t *Thread, now time.Time) error {
	d, err := r.ArtifactDraft(ctx, t.Owner, t.ID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.removeDraft(ctx, r, rec, d, t.ID, now)
}
