package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A late save was made from an older text than the draft holds by now: it is
// refused, and the text it would have covered is kept as a version.

// saveOrKeep stores the save, or keeps the text a late one would cover and
// returns its draft. Another save can come in after the text was read and
// before the lock, or the note become a canvas: then it is read and rendered
// anew, outside the lock again.
func (s *Service) saveOrKeep(ctx context.Context, owner kernel.OwnerID, in DraftInput, now time.Time) (to draftSave, late *Draft, err error) {
	read, view, err := s.readBeforeSave(ctx, owner, in, now)
	if err != nil {
		return draftSave{}, nil, err
	}
	for try := 1; ; try++ {
		to, late, err = s.saveRendered(ctx, owner, in, read, view, now)
		if try == renderTries || !kernel.Is(err, kernel.KindConflict) {
			return to, late, err
		}
		reread, again, readErr := s.readBeforeSave(ctx, owner, in, now)
		if readErr != nil || !cameBetween(read, reread) {
			return to, late, err // refused for something else
		}
		read, view = reread, again
	}
}

// cameBetween reports whether the draft was saved or became a canvas since it
// was read.
func cameBetween(read, now *Draft) bool {
	return now != nil && (read == nil || now.Revision != read.Revision || now.ArtifactID != read.ArtifactID)
}

func (s *Service) saveRendered(ctx context.Context, owner kernel.OwnerID, in DraftInput, read *Draft, view noteRender, now time.Time) (to draftSave, late *Draft, err error) {
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		var err error
		// Committed with the refusal: the text a late save would have
		// covered is a version before its editor hears of it.
		if late, err = s.keepBeforeLateSave(ctx, r, rec, in, view); late != nil || err != nil {
			return err
		}
		to, err = s.draftFor(ctx, r, owner, in, read, now)
		if err != nil {
			return err
		}
		if err := s.checkDraftBlocks(ctx, r, to); err != nil {
			return err
		}
		return to.store(ctx, r, rec, owner, in, now)
	})
	return to, late, err
}

// readBeforeSave reads the draft a save may cover and renders, before the
// transaction, the text a late one would; no text for a save made from the
// draft as it is.
func (s *Service) readBeforeSave(ctx context.Context, owner kernel.OwnerID, in DraftInput, now time.Time) (*Draft, noteRender, error) {
	read, err := draftBefore(ctx, s.store, owner, in)
	if err != nil || read == nil || !in.late(read) {
		return read, noteRender{}, err
	}
	return read, s.renderNote(read, now), nil
}

// keepBeforeLateSave keeps a live draft's text as a version when the save
// was made from an older revision, or without knowing that the canvas has a
// draft by now, and returns that draft: the save is refused.
func (s *Service) keepBeforeLateSave(ctx context.Context, r Repo, rec *recorder, in DraftInput, view noteRender) (*Draft, error) {
	if view.read == nil {
		return nil, nil
	}
	t, d, err := lockReadNote(ctx, r, view.read)
	if err != nil || !in.late(d) {
		return nil, err
	}
	if _, err := s.keepIn(ctx, r, rec, t, d, view); err != nil {
		return nil, err
	}
	return d, nil
}

func (in DraftInput) late(d *Draft) bool {
	return d.Dirty() && !in.began(d) && (in.ID == "" || d.Revision != *in.Revision)
}

// began reports whether an earlier try of this first save made the draft, and
// nothing was saved into it since. Its editor didn't hear of it: the text there
// is its own, and covering it is no reason for a version.
func (in DraftInput) began(d *Draft) bool {
	return in.ID == "" && in.NewID == d.ID && d.UpdatedAt.Equal(d.CreatedAt)
}

// draftBefore is the draft a save may cover: the one it names, or for a first
// save of an app that knows live drafts the one its canvas has. An older app
// finds that draft in its list and asks the person. Nil when there is none.
func draftBefore(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput) (d *Draft, err error) {
	switch {
	case in.Revision == nil:
		return nil, nil
	case in.ID != "":
		d, err = r.GetDraft(ctx, owner, in.ID)
	case in.ArtifactID != "" && in.Live:
		d, err = r.ArtifactDraft(ctx, owner, in.ArtifactID)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	return d, err
}
