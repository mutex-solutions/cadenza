package library

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The owner's own artifacts (ADR-0002): an upload or a canvas is a thread
// whose author is the owner, with no machine or session. Each publish adds a
// post, numbered as the artifact's version; agents read only the latest.
// These rules sit on Thread with the agents' ones, so one viewer, one
// permission check and one library serve both.

// NewOwnerArtifact starts an upload or a canvas of the owner's. It is
// published by adding its first version.
func NewOwnerArtifact(owner kernel.OwnerID, kind, title string, now time.Time) (*Thread, error) {
	if kind != spec.KindUpload && kind != spec.KindCanvas {
		return nil, kernel.Invalid("unknown kind %q", kind).WithFix("use %q or %q", spec.KindUpload, spec.KindCanvas)
	}
	if err := checkText("title", title, true, MaxTitle); err != nil {
		return nil, err
	}
	return &Thread{ID: kernel.NewID("t"), Owner: owner, Author: spec.AuthorOwner, Kind: kind, Title: title,
		Status: spec.ThreadActive, NextSeq: 1, CreatedAt: now, UpdatedAt: now, ReadAt: now}, nil
}

// OwnerMade reports whether the owner made the artifact: an upload or a canvas.
func (t *Thread) OwnerMade() bool { return t.Author == spec.AuthorOwner }

// Version is the number of the latest published version (0 before the first).
func (t *Thread) Version() int { return t.NextSeq - 1 }

// mustBeOwnerMade refuses an action only the owner's own artifacts allow:
// an agent's artifact is renamed by its next post, and deleting agents'
// work comes with deletion and retention (ADR-0017).
func (t *Thread) mustBeOwnerMade(action string) error {
	if t.OwnerMade() {
		return nil
	}
	return kernel.Forbidden("only your uploads and canvases can be %s; %s is an agent's", action, t.ID)
}

// PublishVersion reserves the next version of the owner's artifact, under
// title, and publishes it if it was taken back. A version is final once made.
func (t *Thread) PublishVersion(title string, now time.Time) (int, error) {
	if err := t.mustBeOwnerMade("published"); err != nil {
		return 0, err
	}
	if err := checkText("title", title, true, MaxTitle); err != nil {
		return 0, err
	}
	seq, err := t.AddPost(now)
	if err != nil {
		return 0, err
	}
	t.Title, t.Unpublished, t.ReadAt = title, false, now
	return seq, nil
}

// Rename gives the owner's artifact a new title. Agents see it the next
// time they list or open it; search finds it by the new title only.
func (t *Thread) Rename(title string, now time.Time) error {
	if err := t.mustBeOwnerMade("renamed"); err != nil {
		return err
	}
	if err := checkText("title", title, true, MaxTitle); err != nil {
		return err
	}
	t.Title = title
	t.touchByOwner(now)
	return nil
}

// SetPublished takes the owner's artifact back (false) or publishes it again
// as it was (true). It reports whether anything changed.
func (t *Thread) SetPublished(on bool, now time.Time) (bool, error) {
	if err := t.mustBeOwnerMade("unpublished"); err != nil {
		return false, err
	}
	if on && t.Version() == 0 {
		return false, kernel.Conflict("%s has no version to publish", t.ID).WithFix("publish a draft first")
	}
	if t.Unpublished == !on {
		return false, nil
	}
	t.Unpublished = !on
	t.touchByOwner(now)
	return true, nil
}

// MarkDeleted hides the owner's artifact everywhere. Its rows and files are
// removed later, with deletion and retention (ADR-0017, build step 4e),
// which finds deleted artifacts by status and the time of the delete in
// UpdatedAt.
func (t *Thread) MarkDeleted(now time.Time) error {
	if err := t.mustBeOwnerMade("deleted"); err != nil {
		return err
	}
	t.Status = spec.ThreadDeleted
	t.UpdatedAt = now
	return nil
}

// touchByOwner marks a change the owner made: it moves in the library but
// is not news to them.
func (t *Thread) touchByOwner(now time.Time) {
	t.UpdatedAt = now
	t.ReadAt = now
}
