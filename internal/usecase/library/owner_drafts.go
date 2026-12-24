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
// existing draft; without one, a new draft starts, of a new canvas or of a
// published one, which has one draft. It never replaces another editor's
// text unseen. A save that names the revision it was made from is refused
// when the draft has moved on. One that names none (apps before 0.3.2) is
// taken, and the other text is kept beside it: OtherDraft names its draft.
func (s *Service) SaveDraft(ctx context.Context, owner kernel.OwnerID, in DraftInput) (DraftOutput, error) {
	if err := in.check(); err != nil {
		return DraftOutput{}, err
	}
	if err := s.files.Confirm(ctx, owner, withPreviews(in.Files)); err != nil {
		return DraftOutput{}, err
	}
	now := s.clock.Now()
	var to draftSave
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		var err error
		if to, err = s.draftFor(ctx, r, owner, in, now); err != nil {
			return err
		}
		if err := keepFiles(ctx, r, owner, withPreviews(in.Files)); err != nil {
			return err
		}
		if to.aside != nil {
			if err := createDraft(ctx, r, rec, to.aside, now); err != nil {
				return err
			}
		}
		if to.created {
			return createDraft(ctx, r, rec, to.draft, now)
		}
		if err := r.UpdateDraft(ctx, to.draft); err != nil {
			return err
		}
		_, err = rec.add(ctx, draftEvent(to.draft, to.draft.ArtifactID, now))
		return err
	})
	if err != nil {
		return DraftOutput{}, err
	}
	d := to.draft
	if in.Revision == nil {
		s.unversioned.note(d, in.ClientID, to.moved(in))
	}
	return DraftOutput{ID: d.ID, UpdatedAt: kernel.Millis(d.UpdatedAt), Revision: d.Revision, OtherDraft: to.other}, nil
}

func (in DraftInput) check() error {
	if in.NewID != "" && !kernel.HasPrefix(in.NewID, "d") {
		return kernel.Invalid("new_id is not a draft id").WithFix("leave it out: the server then makes one")
	}
	if err := checkBaseVersion(in.BaseVersion); err != nil {
		return err
	}
	return DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}.check()
}

func checkBaseVersion(n int) error {
	if n < 0 {
		return kernel.Invalid("base_version %d is not a version number", n).WithFix("leave it out when you don't know it")
	}
	return nil
}

func createDraft(ctx context.Context, r Repo, rec *recorder, d *Draft, now time.Time) error {
	if err := r.CreateDraft(ctx, d); err != nil {
		return err
	}
	_, err := rec.add(ctx, draftEvent(d, d.ArtifactID, now))
	return err
}

// draftSave is where a save goes.
type draftSave struct {
	// draft already holds the new content.
	draft   *Draft
	created bool
	// aside is a new draft for the text that draft held, which the save's
	// app may not have shown.
	aside *Draft
	// other is the draft that holds another editor's text, if there is one.
	other string
}

// moved reports whether the save went to another draft or canvas than in named.
func (to draftSave) moved(in DraftInput) bool {
	return (to.created && in.ID != "") || (in.ArtifactID != "" && in.ArtifactID != to.draft.ArtifactID)
}

// draftFor decides where a save goes. A save that names a revision hears
// when its draft or canvas is gone. An app that names none can only show an
// error then and lose the text, so its save starts a new draft.
func (s *Service) draftFor(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput, now time.Time) (draftSave, error) {
	startAnew := func(err error) bool { return in.Revision == nil && kernel.Is(err, kernel.KindNotFound) }
	if in.ID != "" {
		if to, err := s.updatedDraft(ctx, r, owner, in, now); !startAnew(err) {
			return to, err
		}
	}
	artifactID, other := in.ArtifactID, ""
	if artifactID != "" {
		var err error
		if other, err = canvasDraft(ctx, r, owner, artifactID); err != nil && !startAnew(err) {
			return draftSave{}, err
		}
		if other != "" && in.Revision != nil {
			return draftSave{}, draftMovedOn()
		}
		if other != "" || err != nil {
			artifactID = ""
		}
	}
	d, err := newDraft(ctx, r, owner, artifactID, DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}, now)
	if err != nil {
		return draftSave{}, err
	}
	if in.NewID != "" {
		if err := d.nameAs(ctx, r, in.NewID); err != nil {
			return draftSave{}, err
		}
	}
	d.ClientID, d.ClientName, d.BaseVersion = in.ClientID, in.ClientName, in.BaseVersion
	return draftSave{draft: d, created: true, other: other}, nil
}

// nameAs gives a new draft the id its editor made up. The id is taken when an
// earlier try of the same save arrived: that draft is left as it is, and the
// editor reads it before it goes on.
func (d *Draft) nameAs(ctx context.Context, r Repo, id string) error {
	switch _, err := r.GetDraft(ctx, d.Owner, id); {
	case err == nil:
		return draftMovedOn()
	case !kernel.Is(err, kernel.KindNotFound):
		return err
	}
	// Random, not 1: should the id come again after its draft was
	// discarded, an editor of the first one must not match the second.
	d.ID, d.Revision = id, kernel.RandomStart()
	return nil
}

// canvasDraft is the id of the draft the owner's canvas has, "" for none.
func canvasDraft(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string) (string, error) {
	if err := canvasToDraft(ctx, r, owner, artifactID); err != nil {
		return "", err
	}
	d, err := r.ArtifactDraft(ctx, owner, artifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return d.ID, nil
}

// updatedDraft is a save into the draft it names.
func (s *Service) updatedDraft(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput, now time.Time) (draftSave, error) {
	// Compare the revision under the same lock as a canvas rename.
	d, err := r.GetDraftForUpdate(ctx, owner, in.ID)
	if err != nil {
		return draftSave{}, err
	}
	if in.Revision != nil && *in.Revision != d.Revision {
		return draftSave{}, draftMovedOn()
	}
	to, c := draftSave{draft: d}, DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}
	if in.Revision == nil && !s.unversioned.wrote(d, in.ClientID) && !d.holds(c) {
		// The new text stays in this draft, so that the app publishes it to
		// the canvas it shows.
		if to.aside, err = newDraft(ctx, r, owner, "", DraftContent{Title: d.Title, Body: d.Body, Files: d.Files}, now); err != nil {
			return draftSave{}, err
		}
		to.aside.ClientID, to.aside.ClientName = d.ClientID, d.ClientName
		to.other = to.aside.ID
	}
	if in.BaseVersion != 0 {
		d.BaseVersion = in.BaseVersion
	}
	return to, d.Update(c, now)
}

func draftMovedOn() error {
	return kernel.Conflict("the draft was changed somewhere else since you opened it").
		WithFix("read the draft again, then save your text with its revision")
}

// newDraft starts a draft, if the owner has fewer than spec.MaxDrafts.
func newDraft(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string, c DraftContent, now time.Time) (*Draft, error) {
	n, err := r.CountDrafts(ctx, owner)
	if err != nil {
		return nil, err
	}
	if n >= MaxDrafts {
		return nil, kernel.Conflict("you have %d drafts, the most Cadenza keeps", n).
			WithFix("publish or discard some drafts, then start a new one")
	}
	return NewDraft(owner, artifactID, c, now)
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
	out := DraftList{Drafts: make([]DraftSummary, 0, len(ds)), Revisions: true}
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
// revision is the saved draft the person saw: one saved again since stays. It
// is 0 when the app doesn't say.
func (s *Service) DiscardDraft(ctx context.Context, owner kernel.OwnerID, id string, revision int64) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		// Under the row lock: a draft published meanwhile is gone by now.
		d, err := r.GetDraftForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		if revision != 0 && revision != d.Revision {
			return draftMovedOn()
		}
		return s.removeDraft(ctx, r, rec, d, d.ArtifactID, now)
	})
}

// removeDraft deletes a draft, discarded or published to artifactID.
func (s *Service) removeDraft(ctx context.Context, r Repo, rec *recorder, d *Draft, artifactID string, now time.Time) error {
	if err := r.DeleteDraft(ctx, d.Owner, d.ID); err != nil {
		return err
	}
	s.unversioned.forget(d.ID)
	_, err := rec.add(ctx, draftEvent(d, artifactID, now))
	return err
}

func draftEvent(d *Draft, artifactID string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: d.Owner, Kind: eventlogdomain.EventDraftChanged, ThreadID: artifactID, RefID: d.ID, At: at}
}
