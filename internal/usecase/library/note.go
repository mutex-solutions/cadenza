// A canvas that saves itself. Its draft is the text now; a live draft is one
// the server may keep as the canvas's next version by itself: after a pause,
// when the app asks, and before anybody but the owner reads or changes the
// canvas. So what an agent read always has a version number, and no version
// is added over text that is neither a version nor seen by its maker.

package library

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// KeepAfter is how long a live draft rests before the server keeps it.
const KeepAfter = 5 * time.Minute

// KeepEvery is how often the server looks for drafts to keep.
const KeepEvery = time.Minute

// writingFor is how long after a save the owner counts as still writing.
const writingFor = time.Minute

// keepBatch is how many resting drafts are listed at a time.
const keepBatch = 200

// DraftRef names a draft of any account, last saved at UpdatedAt.
type DraftRef struct {
	Owner     kernel.OwnerID
	ID        string
	UpdatedAt time.Time
}

// Dirty reports whether a live draft holds text that is no version yet.
func (d *Draft) Dirty() bool { return d.Live && d.Revision != d.KeptRevision }

// untitled names a canvas that has no title and no word to take one from.
const untitled = "Untitled canvas"

// versionTitle is the title a kept version gets: the draft's, or without
// one the first line of its text, or the first file's name; "" when the
// draft holds nothing.
func (d *Draft) versionTitle() string {
	if t := strings.TrimSpace(textform.Title(d.Title)); t != "" {
		return t
	}
	if line := titleLine(d.Body); line != "" {
		return line
	}
	switch {
	case len(d.Files) > 0:
		return cutTitle(d.Files[0].Name)
	case strings.TrimSpace(d.Body) != "":
		return untitled // only signs, such as ###
	}
	return ""
}

// titleLine is the first line of a text with words, as a title.
func titleLine(body string) string {
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if line != "" {
			return cutTitle(line)
		}
	}
	return ""
}

// cutTitle is s, at most as long as a title may be.
func cutTitle(s string) string {
	return kernel.CleanTitle(kernel.ClipTitle(textform.Compose(s), MaxTitle))
}

// kept is what keeping a draft gave: the canvas, and its latest version.
type kept struct {
	artifactID, postID string
	version            int
	// added: a new version was made, not only found.
	added bool
}

// renderTries is how often a text is read and rendered anew because its owner
// saved it again before the lock was taken.
const renderTries = 5

// A render belongs to one draft revision. Its files, like its text, change
// only with the revision. Never pair the HTML with a later save.
type noteRender struct {
	read        *Draft
	title, html string
	at          time.Time
	writtenOn   int // NoteSave.WrittenOn
}

func (s *Service) renderNote(d *Draft, now time.Time) noteRender {
	view := noteRender{read: d, at: now}
	if d.Dirty() {
		view.title = d.versionTitle()
		view.html = NoteHTML(s.render, d.Body, d.Files)
	}
	return view
}

// keepIn keeps a live draft's text as the next version of its canvas t, nil
// for a draft of none, which then gets its canvas. Text the latest version
// already holds adds nothing, nor does a new canvas without any. A canvas the
// owner cleared gets an empty version: agents must not go on reading the old
// text, nor its first line as the title. The draft stays and goes on being
// saved to. The caller holds the locks of t and d.
func (s *Service) keepIn(ctx context.Context, r Repo, rec *recorder, t *Thread, d *Draft, view noteRender) (kept, error) {
	if d.ID != view.read.ID || d.Revision != view.read.Revision || !view.read.Dirty() {
		return kept{}, movedOn(d)
	}
	var out kept
	var err error
	v := version{draftSeq: d.MentionSeq, title: view.title, body: d.Body, html: view.html, files: d.Files, at: view.at, kept: true, writtenOn: view.writtenOn}
	if t != nil {
		v.title = cmp.Or(v.title, untitled)
	}
	switch {
	case v.title == "":
	case t == nil:
		t, out, err = s.keepFirst(ctx, r, rec, d, v)
	default:
		out, err = s.keepNext(ctx, r, rec, t, v)
	}
	if err != nil {
		return kept{}, err
	}
	if t != nil {
		d.ArtifactID, d.BaseVersion = t.ID, t.Version()
	}
	d.KeptRevision = d.Revision
	if err := r.MarkDraftKept(ctx, d); err != nil {
		return kept{}, err
	}
	_, err = rec.add(ctx, draftEvent(d, d.ArtifactID, view.at))
	return out, err
}

// keepFirst makes the canvas of a draft that had none, with v as its first
// version.
func (s *Service) keepFirst(ctx context.Context, r Repo, rec *recorder, d *Draft, v version) (*Thread, kept, error) {
	t, err := NewOwnerArtifact(d.Owner, librarydomain.KindCanvas, v.title, v.at)
	if err != nil {
		return nil, kept{}, err
	}
	t.ClientID, t.ClientName = d.ClientID, d.ClientName
	out, err := s.keepVersion(ctx, r, rec, t, true, v)
	if err != nil {
		return t, out, err
	}
	return t, out, s.startAudience(ctx, r, rec, t, d, v.at)
}

// startAudience hides canvas t, just created from d, and keeps it for the
// owner, if d says it starts so.
func (s *Service) startAudience(ctx context.Context, r Repo, rec *recorder, t *Thread, d *Draft, now time.Time) error {
	if !d.OnlyOwner {
		return nil
	}
	rule, err := permissiondomain.NewRule(permissiondomain.RuleOwnerOnly, "")
	if err != nil {
		return err
	}
	return s.applyUploadAudience(ctx, r, rec, t, uploadAudience{rule: rule, hidden: true, unsaid: d.unsaid, at: now})
}

// keepNext adds v to canvas t, unless its latest version holds just that.
func (s *Service) keepNext(ctx context.Context, r Repo, rec *recorder, t *Thread, v version) (kept, error) {
	latest, err := latestPost(ctx, r, t)
	if err != nil {
		return kept{}, err
	}
	if latest != nil && t.Title == v.title && latest.Summary == v.body && slices.EqualFunc(attachedFiles(*latest), v.files, equalFile) {
		return kept{artifactID: t.ID, postID: latest.ID, version: latest.Seq}, nil
	}
	return s.keepVersion(ctx, r, rec, t, false, v)
}

// keepVersion adds v to t as a version by the owner.
func (s *Service) keepVersion(ctx context.Context, r Repo, rec *recorder, t *Thread, created bool, v version) (kept, error) {
	out, err := s.publishIn(ctx, r, rec, t, created, v)
	return kept{artifactID: out.ArtifactID, postID: out.PostID, version: out.Version, added: true}, err
}

// latestPost is the latest version of t, nil when it has none.
func latestPost(ctx context.Context, r Repo, t *Thread) (*Post, error) {
	p, err := r.LatestPost(ctx, t.Owner, t.ID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	return p, err
}

// lockNote locks the canvas a draft belongs to, then the draft: the order
// every change of both takes. The canvas is nil for a draft of none.
func lockNote(ctx context.Context, r Repo, owner kernel.OwnerID, draftID string) (*Thread, *Draft, error) {
	read, err := r.GetDraft(ctx, owner, draftID)
	if err != nil {
		return nil, nil, err
	}
	return lockReadNote(ctx, r, read)
}

func lockReadNote(ctx context.Context, r Repo, read *Draft) (*Thread, *Draft, error) {
	owner, draftID := read.Owner, read.ID
	var err error
	var t *Thread
	if read.ArtifactID != "" {
		if t, err = r.GetThreadForUpdate(ctx, owner, read.ArtifactID); err != nil {
			return nil, nil, err
		}
	}
	d, err := r.GetDraftForUpdate(ctx, owner, draftID)
	if err != nil {
		return nil, nil, err
	}
	if d.ArtifactID != read.ArtifactID {
		return nil, nil, kernel.Conflict("the draft changed while it was saved").WithFix("try again")
	}
	return t, d, nil
}

// keepDirty keeps the canvas's live draft inside the transaction, if it holds
// text that is no version yet. The caller holds t's lock.
func (s *Service) keepDirty(ctx context.Context, r Repo, rec *recorder, t *Thread, view noteRender) (kept, error) {
	d, err := dirtyDraft(ctx, r, t.Owner, t.ID)
	if d == nil || err != nil {
		return kept{}, err
	}
	if d, err = r.GetDraftForUpdate(ctx, t.Owner, d.ID); err != nil {
		return kept{}, err
	}
	if !d.Dirty() {
		return kept{}, nil
	}
	return s.keepIn(ctx, r, rec, t, d, view)
}

// dirtyDraft is the canvas's live draft with text that is no version yet,
// nil when there is none.
func dirtyDraft(ctx context.Context, r Drafts, owner kernel.OwnerID, artifactID string) (*Draft, error) {
	d, err := r.ArtifactDraft(ctx, owner, artifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil || !d.Dirty() {
		return nil, err
	}
	return d, nil
}

// KeepNote keeps what the owner wrote in canvas id since its latest version,
// before somebody else reads the canvas, copies it or adds to it. It is its
// own transaction: the version stays when what follows is refused. An
// artifact that is no canvas, or has nothing new, is left alone.
func (s *Service) KeepNote(ctx context.Context, owner kernel.OwnerID, id string) error {
	for try := 1; ; try++ {
		// Who only reads the canvas is not refused because its owner is typing.
		if err := s.keepNoteOnce(ctx, owner, id); try == renderTries || !kernel.Is(err, kernel.KindConflict) {
			return err
		}
	}
}

func (s *Service) keepNoteOnce(ctx context.Context, owner kernel.OwnerID, id string) error {
	d, err := dirtyDraft(ctx, s.store, owner, id)
	if d == nil || err != nil {
		return err
	}
	view := s.renderNote(d, s.clock.Now())
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		_, err = s.keepDirty(ctx, r, rec, t, view)
		return err
	})
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	return err
}

// KeepResting keeps every live draft that had no save for KeepAfter, and
// returns how many it looked at and the first error. One that fails is tried
// again in the next pass and holds up no other: the pass goes on after it.
func (s *Service) KeepResting(ctx context.Context) (int, error) {
	ctx, end := tracework.Start(ctx, "job.keepNotes")
	defer end()
	now := s.clock.Now()
	n := 0
	var first error
	var after DraftRef
	for {
		refs, err := s.store.ListDraftsToKeep(ctx, now.Add(-KeepAfter), after, keepBatch)
		if err != nil {
			return n, err
		}
		for _, ref := range refs {
			if err := s.keepResting(ctx, ref, now); err != nil && !kernel.Is(err, kernel.KindNotFound) && first == nil {
				first = err
			}
		}
		n += len(refs)
		if len(refs) < keepBatch || ctx.Err() != nil {
			return n, cmp.Or(first, ctx.Err())
		}
		after = refs[len(refs)-1]
	}
}

// keepResting keeps one draft, unless it was saved or kept meanwhile.
func (s *Service) keepResting(ctx context.Context, ref DraftRef, now time.Time) error {
	read, err := s.store.GetDraft(ctx, ref.Owner, ref.ID)
	if err != nil || !read.Dirty() || read.UpdatedAt.After(now.Add(-KeepAfter)) {
		return err
	}
	view := s.renderNote(read, now)
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		t, d, err := lockReadNote(ctx, r, read)
		if err != nil {
			return err
		}
		if !d.Dirty() || d.Revision != read.Revision || d.UpdatedAt.After(now.Add(-KeepAfter)) {
			return nil
		}
		_, err = s.keepIn(ctx, r, rec, t, d, view)
		return err
	})
}

// RunKeep runs KeepResting every KeepEvery until ctx ends.
func (s *Service) RunKeep(ctx context.Context, failed func(error)) {
	t := time.NewTicker(KeepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.KeepResting(ctx); err != nil {
				failed(err)
			}
		}
	}
}

// followVersion makes the canvas's live draft hold the version somebody else
// just added, so that the text now is that version. The draft had nothing
// new: the caller checked under t's lock (ownerIsWriting). A draft without a
// title stays so, for t's name was taken from its text, unless the version
// brought back a title somebody wrote (retitled).
func (s *Service) followVersion(ctx context.Context, r Repo, rec *recorder, t *Thread, p *Post, retitled bool) error {
	now := p.CreatedAt
	d, err := r.ArtifactDraft(ctx, t.Owner, t.ID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil || !d.Live {
		return err
	}
	if d, err = r.GetDraftForUpdate(ctx, t.Owner, d.ID); err != nil || !d.Live {
		return err
	}
	c := DraftContent{Title: t.Title, Body: p.Summary, Files: attachedFiles(*p)}
	if d.untitled() && (!retitled || t.Title == cmp.Or((&Draft{Body: c.Body, Files: c.Files}).versionTitle(), untitled)) {
		c.Title = ""
	}
	if err := d.Update(c, now); err != nil {
		return err
	}
	if err := r.UpdateDraft(ctx, d); err != nil {
		return err
	}
	d.BaseVersion, d.KeptRevision = t.Version(), d.Revision
	if err := r.MarkDraftKept(ctx, d); err != nil {
		return err
	}
	_, err = rec.add(ctx, draftEvent(d, t.ID, now))
	return err
}

// ownerIsWriting refuses a version by somebody else while the canvas's live
// draft holds text that is no version yet: it would be made without that
// text. The next try finds it kept.
func ownerIsWriting(ctx context.Context, r Repo, t *Thread) error {
	d, err := dirtyDraft(ctx, r, t.Owner, t.ID)
	if d == nil || err != nil {
		return err
	}
	return kernel.Conflict("your human is writing in canvas %s now", t.ID).
		WithFix("try again in a minute: run `cadenza open %s`, bring the latest version's changes into yours, then post again", t.ID).
		WithArtifact(t.ID)
}

// stillWriting reports whether the owner saved canvas t's live draft within
// the last minute.
func stillWriting(ctx context.Context, r Drafts, t *Thread, now time.Time) bool {
	d, err := r.ArtifactDraft(ctx, t.Owner, t.ID)
	return err == nil && d.Live && now.Sub(d.UpdatedAt) < writingFor
}

// noteDraft names the draft of canvas id for its thread view, nil for none, and
// says whether somebody wrote the title of the canvas (titled).
func (s *Service) noteDraft(ctx context.Context, owner kernel.OwnerID, id string) (*NoteDraft, *bool, error) {
	d, err := s.store.ArtifactDraft(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, d.titled(), nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &NoteDraft{ID: d.ID, Revision: d.Revision, BaseVersion: d.BaseVersion, Live: d.Live, Dirty: d.Dirty(),
		UpdatedAt: kernel.Millis(d.UpdatedAt)}, d.titled(), nil
}

// titled says whether somebody wrote the title of the canvas d belongs to. Only
// a live draft can be without one: a Publish asks for a title. With text that
// is no version yet, d's title is not the canvas's, and nothing is said (nil).
func (d *Draft) titled() *bool {
	yes := true
	if d != nil && d.Live {
		if d.Dirty() {
			return nil
		}
		yes = !d.untitled()
	}
	return &yes
}

// untitled reports whether d's writer gave it no title.
func (d *Draft) untitled() bool { return strings.TrimSpace(d.Title) == "" }

// NoteState is what a copy that keeps up to date needs to know of its
// original: the latest version, and for a canvas when it last changed, by a
// save or a new version.
type NoteState struct {
	Latest int
	Canvas bool
	// Dirty: the canvas holds text that is no version yet.
	Dirty     bool
	ChangedAt time.Time
}

// NoteState is the state of artifact id.
func (s *Service) NoteState(ctx context.Context, owner kernel.OwnerID, id string) (NoteState, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if err != nil {
		return NoteState{}, err
	}
	out := NoteState{Latest: row.Posts, Canvas: row.OwnerMade() && row.Kind == librarydomain.KindCanvas}
	if !out.Canvas {
		return out, nil
	}
	posts, err := s.store.ListPosts(ctx, owner, id)
	if err != nil {
		return NoteState{}, err
	}
	if len(posts) > 0 {
		out.ChangedAt = posts[len(posts)-1].CreatedAt
	}
	d, err := s.store.ArtifactDraft(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return out, nil
	}
	if err != nil {
		return NoteState{}, err
	}
	if d.Live {
		out.Dirty = d.Dirty()
		if d.UpdatedAt.After(out.ChangedAt) {
			out.ChangedAt = d.UpdatedAt
		}
	}
	return out, nil
}
