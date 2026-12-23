package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Drafts are private to the owner: only these owner calls read them,
// and no agent call reaches the drafts table. Their files are recorded for
// the owner but belong to no artifact until published, so no agent gets a
// link to them.

// SaveDraft saves a canvas draft as the owner types: the draft id names an
// existing draft; without one, a new draft starts, or for a published
// canvas its draft (one per canvas) is updated. A save that names the
// revision it was made from is refused when the draft has moved on, so two
// open editors never replace each other's text unseen.
func (s *Service) SaveDraft(ctx context.Context, owner kernel.OwnerID, in DraftInput) (DraftOutput, error) {
	c := DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}
	if err := c.check(); err != nil {
		return DraftOutput{}, err
	}
	if err := s.files.Confirm(ctx, owner, withPreviews(in.Files)); err != nil {
		return DraftOutput{}, err
	}
	now := s.clock.Now()
	var d *Draft
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		var created bool
		var err error
		if d, created, err = s.draftFor(ctx, r, owner, in, now); err != nil {
			return err
		}
		if created {
			d.ClientID, d.ClientName = in.ClientID, in.ClientName
			if err := r.CreateDraft(ctx, d); err != nil {
				return err
			}
		} else if err := r.UpdateDraft(ctx, d); err != nil {
			return err
		}
		_, err = rec.add(ctx, draftEvent(d, d.ArtifactID, now))
		return err
	})
	if err != nil {
		return DraftOutput{}, err
	}
	return DraftOutput{ID: d.ID, UpdatedAt: kernel.Millis(d.UpdatedAt), Revision: d.Revision}, nil
}

// draftFor is the draft a save goes to, already holding the new content,
// and whether it is new.
func (s *Service) draftFor(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput, now time.Time) (*Draft, bool, error) {
	c := DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}
	var d *Draft
	var err error
	switch {
	case in.ID != "":
		d, err = r.GetDraft(ctx, owner, in.ID)
	case in.ArtifactID != "":
		if err := canvasToDraft(ctx, r, owner, in.ArtifactID); err != nil {
			return nil, false, err
		}
		d, err = r.ArtifactDraft(ctx, owner, in.ArtifactID)
		if kernel.Is(err, kernel.KindNotFound) {
			return newDraft(ctx, r, owner, in.ArtifactID, c, now)
		}
	default:
		return newDraft(ctx, r, owner, "", c, now)
	}
	if err != nil {
		return nil, false, err
	}
	if in.Revision != nil && *in.Revision != d.Revision {
		return nil, false, kernel.Conflict("the draft was changed somewhere else since you opened it").
			WithFix("read the draft again, then save your text with its revision")
	}
	return d, false, d.Update(c, now)
}

// newDraft starts a draft, if the owner has fewer than spec.MaxDrafts.
func newDraft(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string, c DraftContent, now time.Time) (*Draft, bool, error) {
	n, err := r.CountDrafts(ctx, owner)
	if err != nil {
		return nil, false, err
	}
	if n >= MaxDrafts {
		return nil, false, kernel.Conflict("you have %d drafts, the most Cadenza keeps", n).
			WithFix("publish or discard some drafts, then start a new one")
	}
	d, err := NewDraft(owner, artifactID, c, now)
	return d, true, err
}

// canvasToDraft checks that a draft may change artifactID: it must be one of
// the owner's canvases. Uploads have no drafts; agents' work is theirs.
func canvasToDraft(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string) error {
	t, err := r.GetThreadForUpdate(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	if !t.OwnerMade() || t.Kind != librarydomain.KindCanvas {
		return kernel.Invalid("%s is not one of your canvases; only canvases have drafts", artifactID)
	}
	return nil
}

// Draft is one of the owner's drafts.
func (s *Service) Draft(ctx context.Context, owner kernel.OwnerID, id string) (DraftView, error) {
	d, err := s.store.GetDraft(ctx, owner, id)
	if err != nil {
		return DraftView{}, err
	}
	return d.Wire(), nil
}

// Drafts lists the owner's drafts, newest change first: new canvases show
// at the top of the library until published or discarded.
func (s *Service) Drafts(ctx context.Context, owner kernel.OwnerID) (DraftList, error) {
	ds, err := s.store.ListDrafts(ctx, owner)
	if err != nil {
		return DraftList{}, err
	}
	out := DraftList{Drafts: make([]DraftSummary, 0, len(ds))}
	for _, d := range ds {
		sum := DraftSummary{ID: d.ID, ArtifactID: d.ArtifactID, Title: d.Title, UpdatedAt: kernel.Millis(d.UpdatedAt)}
		if d.ClientName != "" {
			sum.ClientID, sum.ClientName = d.ClientID, d.ClientName
		}
		out.Drafts = append(out.Drafts, sum)
	}
	return out, nil
}

// DiscardDraft throws a draft away; a published canvas stays as it is.
func (s *Service) DiscardDraft(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		// Under the row lock: a draft published meanwhile is gone by now.
		d, err := r.GetDraftForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		return s.removeDraft(ctx, r, rec, d, d.ArtifactID, now)
	})
}

// removeDraft deletes a draft, discarded or published to artifactID.
func (s *Service) removeDraft(ctx context.Context, r Repo, rec *recorder, d *Draft, artifactID string, now time.Time) error {
	if err := r.DeleteDraft(ctx, d.Owner, d.ID); err != nil {
		return err
	}
	_, err := rec.add(ctx, draftEvent(d, artifactID, now))
	return err
}

func draftEvent(d *Draft, artifactID string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: d.Owner, Kind: eventlogdomain.EventDraftChanged, ThreadID: artifactID, RefID: d.ID, At: at}
}
