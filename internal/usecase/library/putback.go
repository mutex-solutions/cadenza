package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
	if err := s.KeepNote(ctx, owner, id); err != nil {
		return PublishOutput{}, err
	}
	now := s.clock.Now()
	var out PublishOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		if err := t.mayPutBack(in); err != nil {
			return err
		}
		if d, err := dirtyDraft(ctx, r, owner, id); d != nil || err != nil {
			if err != nil {
				return err
			}
			return kernel.Conflict("the canvas was written in since you looked").WithFix("try again").WithArtifact(t.ID)
		}
		seq, err := t.PutBack(old.Title, now)
		if err != nil {
			return err
		}
		if err := r.UpdateThread(ctx, t); err != nil {
			return err
		}
		post := &Post{ID: kernel.NewID("p"), Seq: seq, Title: old.Title, Summary: old.Summary, SummaryHTML: old.SummaryHTML,
			CreatedAt: now, Attachments: old.Attachments, RestoredFrom: old.Seq}
		out = PublishOutput{ArtifactID: t.ID, PostID: post.ID, Version: seq}
		if err := addOwnerPost(ctx, r, rec, t, post, refs); err != nil {
			return err
		}
		return s.followVersion(ctx, r, rec, t, post, now)
	})
	return out, err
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
		t.Title = title
	}
	t.ReadAt = now
	return seq, nil
}
