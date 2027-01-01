package library

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ownerRetryKey is the retry id an owner's post is stored under. The posts'
// key is (session, retry id) and the owner's posts have no session, so the
// key carries the owner: two accounts may use the same retry id.
func ownerRetryKey(owner kernel.OwnerID, retryID string) string {
	return "owner:" + string(owner) + ":" + retryID
}

// PublishDraft publishes a canvas draft as the canvas's next version:
// a new canvas for a draft of none. The draft goes; agents that can read the
// canvas see the new version. Only the text the caller saw is published: the
// revision it names, or without one, what it saved last (unversionedSaves).
// It is refused when the canvas has a newer version than the text was made
// from (unseen).
func (s *Service) PublishDraft(ctx context.Context, owner kernel.OwnerID, in PublishDraftInput) (PublishOutput, error) {
	if err := checkBaseVersion(in.BaseVersion); err != nil {
		return PublishOutput{}, err
	}
	d, err := s.store.GetDraft(ctx, owner, in.ID)
	if err != nil {
		return PublishOutput{}, err
	}
	if in.Revision == 0 {
		if err := s.unversioned.mayPublish(d, in.ClientID); err != nil {
			return PublishOutput{}, err
		}
	} else if in.Revision != d.Revision {
		if in.Keep {
			return PublishOutput{}, movedOn(d)
		}
		return PublishOutput{}, draftMovedOn()
	}
	if in.Keep {
		return s.keepNow(ctx, d, in)
	}
	if err := d.publishable(); err != nil {
		return PublishOutput{}, err
	}
	if err := s.files.Confirm(ctx, owner, withPreviews(d.Files)); err != nil {
		return PublishOutput{}, err
	}
	s.startAsNewNote(ctx, d)
	now := s.clock.Now()
	v := version{draftSeq: d.MentionSeq, title: d.Title, body: d.Body, html: NoteHTML(s.render, d.Body, d.Files), files: d.Files, at: now}
	var out PublishOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		t, created, err := s.draftCanvas(ctx, r, d, in.BaseVersion, now)
		if err != nil {
			return err
		}
		if out, err = s.publishIn(ctx, r, rec, t, created, v); err != nil {
			return err
		}
		if created {
			if err := s.startAudience(ctx, r, rec, t, d, now); err != nil {
				return err
			}
		}
		return s.removeDraft(ctx, r, rec, d, t.ID, now)
	})
	return out, err
}

// keepNow keeps a live draft's text as a version because its app asks, when
// the owner leaves the canvas. The draft stays. read is the draft as the
// caller saw it, in.BaseVersion the version the app made it from, 0 when it
// doesn't say.
func (s *Service) keepNow(ctx context.Context, read *Draft, in PublishDraftInput) (PublishOutput, error) {
	if !read.Live {
		if read.ArtifactID == "" {
			// It isn't kept because there is no place for it (updatedDraft).
			if err := s.checkPlace(ctx, s.store, read.Owner); err != nil {
				return PublishOutput{}, err
			}
		}
		return PublishOutput{}, kernel.Invalid("draft %s is not kept by the server", read.ID).
			WithFix("save it with live first, or publish without keep")
	}
	if err := s.files.Confirm(ctx, read.Owner, withPreviews(read.Files)); err != nil {
		return PublishOutput{}, err
	}
	now := s.clock.Now()
	view := s.renderNote(read, now)
	view.writtenOn = in.WrittenOn
	var out kept
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		t, d, err := lockNote(ctx, r, read.Owner, read.ID)
		if err != nil {
			return err
		}
		if d.Revision != read.Revision {
			return movedOn(d)
		}
		if !d.Dirty() {
			out = kept{artifactID: d.ArtifactID, version: d.BaseVersion}
			if t != nil {
				latest, err := latestPost(ctx, r, t)
				if err != nil || latest == nil {
					return err
				}
				out.postID, out.version = latest.ID, latest.Seq
			}
			return nil
		}
		if base := in.BaseVersion; t != nil && base != 0 && base != t.Version() {
			return notFromLatest(t, base)
		}
		out, err = s.keepIn(ctx, r, rec, t, d, view)
		return err
	})
	return PublishOutput{ArtifactID: out.artifactID, PostID: out.postID, Version: out.version}, err
}

// draftCanvas is the canvas a draft publishes to. It checks inside the
// transaction that the draft is still the one that was read and rendered
// before it: a save in between fails the publish rather than publishing
// text that differs from the draft. So does a version the text was not made
// from; base is what the app says about that (unseen). A new canvas needs a
// place under the artifact limit.
func (s *Service) draftCanvas(ctx context.Context, r Repo, read *Draft, base int, now time.Time) (*Thread, bool, error) {
	// Take the thread lock before the draft lock, as save and delete do, so
	// publishing a canvas draft cannot deadlock with either.
	var t *Thread
	if read.ArtifactID == "" {
		if err := r.LockOwner(ctx, read.Owner); err != nil {
			return nil, false, err
		}
	} else {
		var err error
		if t, err = r.GetThreadForUpdate(ctx, read.Owner, read.ArtifactID); err != nil {
			return nil, false, err
		}
	}
	d, err := r.GetDraftForUpdate(ctx, read.Owner, read.ID)
	if err != nil {
		return nil, false, err
	}
	// Keeping a new canvas gives the draft its canvas, not a new revision.
	if d.Revision != read.Revision || d.ArtifactID != read.ArtifactID {
		return nil, false, kernel.Conflict("the draft changed while it was published").WithFix("publish it again")
	}
	if t != nil {
		return t, false, unseen(ctx, r, t, d, base)
	}
	if err := s.checkPlace(ctx, r, d.Owner); err != nil {
		return nil, false, err
	}
	if t, err = NewOwnerArtifact(d.Owner, librarydomain.KindCanvas, d.Title, now); err != nil {
		return nil, false, err
	}
	// A new canvas belongs to the client its draft was started on.
	t.ClientID, t.ClientName = d.ClientID, d.ClientName
	return t, true, nil
}

// unseen refuses to publish d over a version of t its text was not made from.
// base is the version the app names; an app before 0.3.5 names none (0), and
// then the draft's own counts. A draft that has none either is refused when a
// version was added after it was begun.
func unseen(ctx context.Context, r Repo, t *Thread, d *Draft, base int) error {
	if base != 0 {
		if base == t.Version() {
			return nil
		}
		return kernel.Conflict("the note is at version %d now; your text was made from version %d", t.Version(), base).
			WithFix("look at the latest version, then publish with base_version %d to add yours", t.Version()).
			WithArtifact(t.ID)
	}
	if d.BaseVersion == t.Version() {
		return nil
	}
	if d.BaseVersion == 0 {
		posts, err := r.ListPosts(ctx, t.Owner, t.ID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(posts, func(p Post) bool { return p.CreatedAt.After(d.CreatedAt) }) {
			return nil
		}
	}
	return kernel.Conflict("version %d was added since you began this draft; nothing was published, and your draft is kept", t.Version()).
		WithFix("update the app, or open the draft in the web app: it asks which text to keep").
		WithArtifact(t.ID)
}

// version is what one publish adds: the title, a canvas's Markdown body
// and its HTML, and the files, at the time of the publish.
type version struct {
	title, body, html, lang string
	files                   []media.FileRef
	// blocks are filled templates, each at its Index among the attachments
	// with the files around them; blockFiles are the files they point to.
	blocks     []Attachment
	blockFiles []media.FileRef
	retryID    string
	at         time.Time
	// kept: the server keeps it by itself (Thread.KeepVersion).
	kept     bool
	draftSeq int64
	// writtenOn is NoteSave.WrittenOn.
	writtenOn int
}

// attachments are the version's files in order, around its filled
// templates.
func (v version) attachments() []Attachment {
	at := map[int]Attachment{}
	for _, b := range v.blocks {
		at[b.Index] = b
	}
	out := make([]Attachment, 0, len(v.files)+len(v.blocks))
	next := 0
	for i := 0; i < len(v.files)+len(v.blocks); i++ {
		if b, ok := at[i]; ok {
			out = append(out, b)
			continue
		}
		f := v.files[next]
		next++
		out = append(out, Attachment{Index: i, File: &f})
	}
	return out
}

// publishIn stores the next version of t inside the transaction, creating
// t when it is new.
func (s *Service) publishIn(ctx context.Context, r Repo, rec *recorder, t *Thread, created bool, v version) (PublishOutput, error) {
	now := v.at
	add := t.PublishVersion
	if v.kept {
		add = t.KeepVersion
	}
	seq, err := add(v.title, now)
	if err != nil {
		return PublishOutput{}, err
	}
	if err := s.saveOwnerArtifact(ctx, r, rec, t, created); err != nil {
		return PublishOutput{}, err
	}
	used := withPreviews(append(slices.Clone(v.files), v.blockFiles...))
	post := &Post{ID: kernel.NewID("p"), Seq: seq, Title: t.Title, Lang: v.lang, Summary: v.body, SummaryHTML: v.html, CreatedAt: now,
		Attachments: v.attachments(), draftSeq: v.draftSeq, BaseSeq: begunOn(v.writtenOn, seq)}
	if v.retryID != "" {
		post.RetryID = ownerRetryKey(t.Owner, v.retryID)
	}
	if err := rec.addOwnerPost(ctx, t, post, used, ByPerson(t.Owner)); err != nil {
		return PublishOutput{}, err
	}
	return PublishOutput{ArtifactID: t.ID, PostID: post.ID, Version: seq}, nil
}

// addOwnerPost stores a version the owner made of t, keeps its files from a
// purge, records it, and closes the reviews of the versions before.
func (rec *recorder) addOwnerPost(ctx context.Context, t *Thread, post *Post, used []media.FileRef, by TraceActor) error {
	r := rec.repo
	if err := keepFiles(ctx, r, t.Owner, used); err != nil {
		return err
	}
	post.Owner, post.ThreadID, post.Files = t.Owner, t.ID, hashes(used)
	if post.RetryID == "" {
		post.RetryID = ownerRetryKey(t.Owner, post.ID)
	}
	if err := r.CreatePost(ctx, post); err != nil {
		return err
	}
	if _, err := rec.add(ctx, ownerEvent(t.Owner, eventlogdomain.EventArtifactPublished, t, post.ID, post.CreatedAt)); err != nil {
		return err
	}
	if err := tracePost(ctx, rec, t, by, post); err != nil {
		return err
	}
	if t.OpenQuestions == 0 {
		return nil
	}
	qs, err := r.ListOpenReviews(ctx, t.Owner, t.ID)
	if err != nil {
		return err
	}
	for i := range qs {
		ev := ownerEvent(t.Owner, eventlogdomain.EventQuestionChanged, t, qs[i].ID, post.CreatedAt)
		if err := closeReview(ctx, r, rec, &qs[i], post.ID, ev); err != nil {
			return err
		}
	}
	return nil
}

// saveOwnerArtifact creates or updates the owner's artifact, recording its
// creation.
func (s *Service) saveOwnerArtifact(ctx context.Context, r Repo, rec *recorder, t *Thread, created bool) error {
	if !created {
		return r.UpdateThread(ctx, t)
	}
	if err := r.AddThread(ctx, t); err != nil {
		return err
	}
	_, err := rec.add(ctx, ownerEvent(t.Owner, eventlogdomain.EventThreadCreated, t, t.ID, t.CreatedAt))
	return err
}

// replay is the result of an upload already made with this retry id, read
// inside the upload's transaction. Its artifact deleted since, it is "not
// found": the upload is not made again.
func replay(ctx context.Context, r Repo, owner kernel.OwnerID, retryID string) (PublishOutput, bool, error) {
	if retryID == "" {
		return PublishOutput{}, false, nil
	}
	p, err := r.GetPostByRetry(ctx, owner, "", ownerRetryKey(owner, retryID))
	switch {
	case kernel.Is(err, kernel.KindNotFound):
		return PublishOutput{}, false, nil
	case err != nil:
		return PublishOutput{}, false, err
	}
	if _, err := r.GetThread(ctx, owner, p.ThreadID); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return PublishOutput{}, true, kernel.NotFound("the upload with retry id %s was deleted", retryID).
				WithFix("upload again with a new retry_id")
		}
		return PublishOutput{}, true, err
	}
	return PublishOutput{ArtifactID: p.ThreadID, PostID: p.ID, Version: p.Seq}, true, nil
}

// withPreviews is the files and the previews of those that have one.
func withPreviews(files []media.FileRef) []media.FileRef {
	c := checked{}
	for _, f := range files {
		c.addFile(f)
	}
	return c.refs
}
