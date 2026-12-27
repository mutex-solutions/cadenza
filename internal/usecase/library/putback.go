package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// PutBackInput names an earlier version of an artifact to put back.
type PutBackInput struct {
	Version int
	// BaseVersion is the newest version the person has seen: when the
	// artifact has another one by now, nothing is put back.
	BaseVersion int
}

// PutBack adds a new version with the content of an earlier one, of the
// owner's artifact or an agent's. Nothing is erased: the versions between and
// a draft stay. The new version is the owner's and asks no question again.
func (s *Service) PutBack(ctx context.Context, owner kernel.OwnerID, id string, in PutBackInput) (PublishOutput, error) {
	return s.PutBackAs(ctx, own(owner, id), in)
}

// PutBackAs is PutBack for who may edit the artifact. The version an invited
// person puts back is theirs: it renames nothing, and the owner's read mark
// stays. While the owner's draft holds text that is no version yet it waits,
// since what they are writing is not an invited person's to publish.
func (s *Service) PutBackAs(ctx context.Context, x Reach, in PutBackInput) (PublishOutput, error) {
	owner, id := x.owner, x.id
	if in.Version < 1 || in.BaseVersion < 1 {
		return PublishOutput{}, kernel.Invalid("putting a version back needs its number and the newest version's").
			WithFix("send version and base_version, both from 1")
	}
	// A version is final once made, so it is read before the lock.
	old, err := s.versionToPutBack(ctx, owner, id, in.Version)
	if err != nil {
		return PublishOutput{}, err
	}
	refs := withPreviews(postFiles(*old))
	if err := s.files.Confirm(ctx, owner, refs); err != nil {
		return PublishOutput{}, err
	}
	// What the owner wrote since the latest version is kept first: it is
	// then a newer version, and the person looks at it before putting back.
	if x.Owned() {
		if err := s.KeepNote(ctx, owner, id); err != nil {
			return PublishOutput{}, err
		}
	}
	var out PublishOutput
	write := func(r Repo, rec *recorder) error {
		w, err := holdToPutBack(ctx, r, x)
		if err != nil {
			return err
		}
		t, now := w.t, s.clock.Now()
		if err := mayPutBackNow(ctx, r, w, in, now); err != nil {
			return err
		}
		if err := s.countVersion(ctx, r, x, old.Summary, now); err != nil {
			return err
		}
		before, title := t.Title, w.titleBack(old)
		seq, err := t.PutBack(title, now)
		if err != nil {
			return err
		}
		if err := r.UpdateThread(ctx, t); err != nil {
			return err
		}
		post := &Post{ID: kernel.NewID("p"), Seq: seq, Title: textform.Title(title), Author: x.author(), Lang: old.Lang, Summary: old.Summary, SummaryHTML: old.SummaryHTML,
			CreatedAt: now, Attachments: old.Attachments, RestoredFrom: old.Seq}
		out = PublishOutput{ArtifactID: t.ID, PostID: post.ID, Version: seq}
		if err := rec.addOwnerPost(ctx, t, post, refs, w.by.actor()); err != nil {
			return err
		}
		if err := s.followVersion(ctx, r, rec, t, post, title != before); err != nil {
			return err
		}
		return w.wrote(ctx, r, now)
	}
	err = s.onceOwnerRests(ctx, x, func() error { return s.tx(ctx, write) })
	return out, err
}

// titleBack is the title the version gets: a canvas takes the old one again,
// but only its owner renames it.
func (w held) titleBack(old *Post) string {
	if !w.by.Owned() && w.t.Kind == librarydomain.KindCanvas {
		return w.t.Title
	}
	return old.Title
}

// mayPutBackNow is mayPutBack, and refuses while the owner's draft holds text
// that is no version yet.
func mayPutBackNow(ctx context.Context, r Repo, w held, in PutBackInput, now time.Time) error {
	if err := w.t.mayPutBack(in); err != nil {
		return err
	}
	return ownerAtRest(ctx, r, w, now)
}

// holdToPutBack locks the artifact a person adds a version to. No agent's reply
// goes out, so the owner's own needs no machine.
func holdToPutBack(ctx context.Context, r Repo, x Reach) (held, error) {
	if !x.Owned() {
		return holdFor(ctx, r, x, holding{id: x.id})
	}
	t, err := r.GetThreadForUpdate(ctx, x.owner, x.id)
	return held{t: t, by: x}, err
}

// versionToPutBack is version n of the artifact, refused when it only asks a
// question.
func (s *Service) versionToPutBack(ctx context.Context, owner kernel.OwnerID, id string, n int) (*Post, error) {
	if _, err := s.store.GetThread(ctx, owner, id); err != nil {
		return nil, err
	}
	posts, err := s.store.ListPosts(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	qs, err := s.store.ListQuestions(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	questions := questionPosts(posts, qs)
	for i := range posts {
		if posts[i].Seq != n {
			continue
		}
		if questions[posts[i].ID] {
			return nil, kernel.Invalid("number %d of %s is a question, not a version", n, id).WithFix("pick a version of the work")
		}
		return &posts[i], nil
	}
	return nil, kernel.Invalid("artifact %s has no version %d", id, n).WithFix("pick one of its versions")
}

// mayPutBack refuses when the person has not seen the newest version, or
// asks for that one.
func (t *Thread) mayPutBack(in PutBackInput) error {
	if in.BaseVersion != t.Version() {
		return kernel.Conflict("a newer version was added since you looked").
			WithFix("look at the latest version, then put the old one back with base_version %d", t.Version()).
			WithArtifact(t.ID)
	}
	if in.Version == t.Version() {
		return kernel.Invalid("version %d is already the latest", in.Version)
	}
	return nil
}

// PutBack reserves the version that repeats an earlier one titled title. A
// canvas takes that title again, as it is part of its text. Unlike a new
// version it doesn't publish what the owner took back, nor answer the changes
// they asked an agent for.
func (t *Thread) PutBack(title string, now time.Time) (int, error) {
	status := t.Status
	seq, err := t.AddPost(now)
	if err != nil {
		return 0, err
	}
	if status == librarydomain.ThreadChangesRequested {
		t.Status = status
	}
	if t.Kind == librarydomain.KindCanvas {
		t.Title = textform.Title(title)
	}
	t.ReadAt = now
	return seq, nil
}
