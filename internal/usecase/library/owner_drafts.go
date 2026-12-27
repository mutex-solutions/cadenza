package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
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
	if in.begins() && len(in.Files) > 0 {
		if err := s.roomUnlessMade(ctx, owner, func() error { return begunBefore(ctx, s.store, owner, in.NewID) }); err != nil {
			return DraftOutput{}, err
		}
	}
	if err := s.files.Confirm(ctx, owner, withPreviews(in.Files)); err != nil {
		return DraftOutput{}, err
	}
	now := s.clock.Now()
	read, err := draftBefore(ctx, s.store, owner, in)
	if err != nil {
		return DraftOutput{}, err
	}
	var view noteRender
	if read != nil && in.late(read) {
		view = s.renderNote(read, now)
	}
	var to draftSave
	var late *Draft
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
		return to.store(ctx, r, rec, owner, in, now)
	})
	if err != nil {
		return DraftOutput{}, err
	}
	if late != nil {
		return DraftOutput{}, movedOn(late)
	}
	d := to.draft
	if in.Revision == nil {
		s.unversioned.note(d, in.ClientID, to.moved(in))
	}
	return DraftOutput{ID: d.ID, Title: d.Title, UpdatedAt: kernel.Millis(d.UpdatedAt), Revision: d.Revision, OtherDraft: to.other,
		ArtifactID: d.ArtifactID, BaseVersion: d.BaseVersion}, nil
}

// store writes the chosen draft and any displaced text.
func (to draftSave) store(ctx context.Context, r Repo, rec *recorder, owner kernel.OwnerID, in DraftInput, now time.Time) error {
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
	_, err := rec.add(ctx, draftEvent(to.draft, to.draft.ArtifactID, now))
	return err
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
	return d.Dirty() && (in.ID == "" || d.Revision != *in.Revision)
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

// goLive checks a save that makes d a draft the server keeps. On a canvas
// its text must have been made from the latest version, or keeping it would
// cover one its writer has not seen. A draft from before, of no canvas yet,
// stays for the owner only once it becomes one; without a place for that
// canvas it stays a private draft, whose words are saved all the same.
func (s *Service) goLive(ctx context.Context, r Repo, t *Thread, d *Draft, in DraftInput) (bool, error) {
	if t == nil {
		err := s.checkPlace(ctx, r, d.Owner)
		if kernel.Is(err, kernel.KindForbidden) {
			return false, nil
		}
		d.OnlyOwner = true
		return true, err
	}
	if in.BaseVersion != t.Version() {
		return false, notFromLatest(t, in.BaseVersion)
	}
	return true, nil
}

func notFromLatest(t *Thread, base int) error {
	return kernel.Conflict("the canvas is at version %d now; your text was made from version %d", t.Version(), base).
		WithFix("read the latest version, bring its changes into yours, then save with base_version %d", t.Version()).
		WithArtifact(t.ID)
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
func (s *Service) draftFor(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput, read *Draft, now time.Time) (draftSave, error) {
	startAnew := func(err error) bool { return in.Revision == nil && kernel.Is(err, kernel.KindNotFound) }
	if in.ID != "" {
		if to, err := s.updatedDraft(ctx, r, owner, in, read, now); !startAnew(err) {
			return to, err
		}
	}
	artifactID, other := in.ArtifactID, ""
	if artifactID != "" {
		var err error
		var rest *Draft
		if rest, other, err = canvasDraft(ctx, r, owner, &in); err != nil && !startAnew(err) {
			return draftSave{}, err
		}
		switch {
		case rest != nil:
			// An app from before 0.3.7 doesn't list the draft of a canvas
			// at rest, which holds the canvas's own text.
			return draftSave{draft: rest}, rest.takeFromOlderApp(in, now)
		case other != "" && in.Revision != nil:
			return draftSave{}, draftMovedOn().WithArtifact(artifactID)
		case other != "" || err != nil:
			artifactID = ""
		}
	}
	ds, err := s.startDraft(ctx, r, owner, in, artifactID, now)
	ds.other = other
	return ds, err
}

// startDraft is a save that begins a draft, of canvas artifactID or of none.
func (s *Service) startDraft(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput, artifactID string, now time.Time) (draftSave, error) {
	if in.NewID != "" {
		// Before the limits, which an earlier try of the same save may have filled.
		switch err := begunBefore(ctx, r, owner, in.NewID); {
		case err == nil:
			return draftSave{}, draftMovedOn()
		case !kernel.Is(err, kernel.KindNotFound):
			return draftSave{}, err
		}
	}
	// Refused only as it begins, before there is text to lose. The save of an
	// older app whose draft or canvas is gone keeps its words as a private
	// draft, also over the limit: publishing that needs a place (checkPlace).
	if artifactID == "" && (in.begins() || in.Live) {
		if err := s.checkQuota(ctx, r, owner); err != nil {
			return draftSave{}, err
		}
	}
	d, err := newDraft(ctx, r, owner, artifactID, DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}, now)
	if err != nil {
		return draftSave{}, err
	}
	if in.NewID != "" {
		// Random, not 1: should the id come again after its draft was
		// discarded, an editor of the first one must not match the second.
		d.ID, d.Revision = in.NewID, kernel.RandomStart()
	}
	d.ClientID, d.ClientName, d.BaseVersion = in.ClientID, in.ClientName, in.BaseVersion
	d.Live, d.OnlyOwner = in.Live, in.Live && in.OnlyYou && artifactID == ""
	return draftSave{draft: d, created: true}, nil
}

// begins reports whether the save starts a new note: it names no draft and no
// canvas to go on from.
func (in DraftInput) begins() bool { return in.ID == "" && in.ArtifactID == "" }

// begunBefore is NotFound unless an earlier try of the same save arrived: then
// the draft has the id its editor made up. It is left as it is, and the editor
// reads it before it goes on.
func begunBefore(ctx context.Context, r Repo, owner kernel.OwnerID, id string) error {
	_, err := r.GetDraft(ctx, owner, id)
	return err
}

// canvasDraft finds the existing draft or takes the title for a new one
// under the same lock as Rename.
//
// rest is the canvas's live draft when it holds nothing but the latest
// version and the save comes from an app that can't know of it: the save
// goes into it.
func canvasDraft(ctx context.Context, r Repo, owner kernel.OwnerID, in *DraftInput) (rest *Draft, other string, err error) {
	t, err := r.GetThreadForUpdate(ctx, owner, in.ArtifactID)
	if err != nil {
		return nil, "", err
	}
	if !t.isNote() {
		return nil, "", kernel.Invalid("%s is not one of your canvases; only canvases have drafts", in.ArtifactID)
	}
	if in.BaseTitle != nil && librarydomain.DraftFollowsRename(textform.Compose(in.Title), textform.Compose(*in.BaseTitle)) {
		in.Title = t.Title
	}
	d, err := r.ArtifactDraft(ctx, owner, in.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		if in.Live && in.BaseVersion != t.Version() {
			return nil, "", notFromLatest(t, in.BaseVersion)
		}
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if rest, err = restingDraft(ctx, r, d, in); rest != nil || err != nil {
		return rest, "", err
	}
	return nil, d.ID, nil
}

// restingDraft is d locked, when it is a live draft with nothing but the
// latest version in it and the save is one of an app that knows no live
// drafts. Such an app doesn't list the draft, so refusing would leave it no
// way to save; the text it covers is a version. When it was made from an
// earlier one, its Publish says so (unseen).
func restingDraft(ctx context.Context, r Repo, d *Draft, in *DraftInput) (*Draft, error) {
	atRest := func(d *Draft) bool { return d.Live && !d.Dirty() }
	if !atRest(d) || in.Live {
		return nil, nil
	}
	d, err := r.GetDraftForUpdate(ctx, d.Owner, d.ID)
	if err != nil || !atRest(d) {
		return nil, err
	}
	return d, nil
}

// takeFromOlderApp puts the save of an app from before 0.3.7 into the draft
// of a canvas at rest. The draft is private from then on.
func (d *Draft) takeFromOlderApp(in DraftInput, now time.Time) error {
	d.Live = false
	if in.BaseVersion != 0 {
		d.BaseVersion = in.BaseVersion
	}
	if in.ClientID != "" {
		d.ClientID, d.ClientName = in.ClientID, in.ClientName
	}
	return d.Update(DraftContent{Title: in.Title, Body: in.Body, Files: in.Files}, now)
}

// lockForSave locks a live note's canvas before its draft. A private
// draft only needs the same lock as a rename.
func (in DraftInput) lockForSave(ctx context.Context, r Repo, owner kernel.OwnerID, read *Draft) (*Thread, *Draft, error) {
	if !in.Live {
		d, err := r.GetDraftForUpdate(ctx, owner, in.ID)
		return nil, d, err
	}
	if read != nil {
		return lockReadNote(ctx, r, read)
	}
	return lockNote(ctx, r, owner, in.ID)
}

// updatedDraft is a save into the draft it names.
func (s *Service) updatedDraft(ctx context.Context, r Repo, owner kernel.OwnerID, in DraftInput, read *Draft, now time.Time) (draftSave, error) {
	t, d, err := in.lockForSave(ctx, r, owner, read)
	if err != nil {
		return draftSave{}, err
	}
	if in.Revision != nil && *in.Revision != d.Revision {
		return draftSave{}, movedOn(d)
	}
	if in.Live && !d.Live {
		if in.Live, err = s.goLive(ctx, r, t, d, in); err != nil {
			return draftSave{}, err
		}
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
	// A live draft's base is the server's: every version added since was
	// kept from it or put into it.
	if in.BaseVersion != 0 && (!in.Live || !d.Live) {
		d.BaseVersion = in.BaseVersion
	}
	d.Live = in.Live
	return to, d.Update(c, now)
}

// movedOn is draftMovedOn naming the draft's canvas, where the editor finds
// the text now.
func movedOn(d *Draft) *kernel.Error {
	err := draftMovedOn()
	if d.ArtifactID == "" {
		return err
	}
	return err.WithArtifact(d.ArtifactID)
}

func draftMovedOn() *kernel.Error {
	return kernel.Conflict("the draft was changed somewhere else since you opened it").
		WithFix("read the draft again, then save your text with its revision")
}

// newDraft starts a draft. Of no canvas yet, the owner may have at most
// MaxDrafts.
func newDraft(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string, c DraftContent, now time.Time) (*Draft, error) {
	if artifactID != "" {
		return NewDraft(owner, artifactID, c, now)
	}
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
		if d.Live && !d.Dirty() && d.ArtifactID != "" {
			// A canvas at rest: its draft is the latest version's text.
			continue
		}
		sum := DraftSummary{ID: d.ID, ArtifactID: d.ArtifactID, Title: d.Title, UpdatedAt: kernel.Millis(d.UpdatedAt),
			Live: d.Live, Dirty: d.Dirty()}
		if d.ClientName != "" {
			sum.ClientID, sum.ClientName = d.ClientID, d.ClientName
		}
		out.Drafts = append(out.Drafts, sum)
	}
	return out, nil
}

// DiscardDraft throws a draft away; a published canvas stays as it is.
// revision is the saved draft the person saw: one saved again since stays. It
// is 0 when the app doesn't say. It gives the canvas the draft belonged to,
// empty when it never became one.
func (s *Service) DiscardDraft(ctx context.Context, owner kernel.OwnerID, id string, revision int64) (artifactID string, err error) {
	now := s.clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		// Under the row lock: a draft published meanwhile is gone by now.
		d, err := r.GetDraftForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		if revision != 0 && revision != d.Revision {
			return draftMovedOn()
		}
		artifactID = d.ArtifactID
		return s.removeDraft(ctx, r, rec, d, d.ArtifactID, now)
	})
	return artifactID, err
}

// removeDraft deletes a draft, discarded or published to artifactID.
func (s *Service) removeDraft(ctx context.Context, r Repo, rec *recorder, d *Draft, artifactID string, now time.Time) error {
	if err := r.DeleteDraft(ctx, d.Owner, d.ID); err != nil {
		return err
	}
	s.unversioned.forget(d)
	_, err := rec.add(ctx, draftEvent(d, artifactID, now))
	return err
}

func draftEvent(d *Draft, artifactID string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: d.Owner, Kind: eventlogdomain.EventDraftChanged, ThreadID: artifactID, RefID: d.ID, At: at}
}
