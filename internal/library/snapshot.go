package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// KindPost is the kind of an agent's artifact in a copy.
const KindPost = "post"

// Snapshot is one frozen version of an artifact: what a copy holds
// (ADR-0022). Files are the version's attached files, to copy along.
type Snapshot struct {
	Content spec.CopyContent
	Files   []media.FileRef
	// Own is true when the agent asking may continue the artifact: it made
	// it, so it may publish it (R29). Always false for the owner's reads.
	Own bool
}

// Snapshot is the latest published version of one of the owner's artifacts.
func (s *Service) Snapshot(ctx context.Context, owner kernel.OwnerID, id string) (Snapshot, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return Snapshot{}, kernel.NotFound("artifact %s not found", id)
	}
	if err != nil {
		return Snapshot{}, err
	}
	return s.snapshot(ctx, row)
}

// AgentSnapshot is Snapshot for an agent, through the permission check:
// hidden or missing is "not found", listed but unreadable is refused. Own
// says whether it may publish it without asking.
func (s *Service) AgentSnapshot(ctx context.Context, a Actor, id string) (Snapshot, error) {
	p, err := s.policy(ctx, a, id)
	if err != nil {
		return Snapshot{}, err
	}
	row, err := s.store.GetThreadRow(ctx, a.Owner, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return Snapshot{}, err
	}
	var t *Thread
	if row != nil {
		t = &row.Thread
	}
	switch decide(p, t) {
	case permission.Unseen:
		return Snapshot{}, permission.NotFound(id)
	case permission.Ask:
		return Snapshot{}, permission.NotReadable(id)
	}
	snap, err := s.snapshot(ctx, row)
	snap.Own = row.ContinuableBy(a, row.Holder, s.clock.Now())
	return snap, err
}

// LatestVersion is the artifact's latest published version.
func (s *Service) LatestVersion(ctx context.Context, owner kernel.OwnerID, id string) (int, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if err != nil {
		return 0, err
	}
	return row.Posts, nil
}

func (s *Service) snapshot(ctx context.Context, row *ThreadRow) (Snapshot, error) {
	posts, err := s.store.ListPosts(ctx, row.Owner, row.ID)
	if err != nil {
		return Snapshot{}, err
	}
	if len(posts) == 0 {
		return Snapshot{}, kernel.Conflict("artifact %s has no published version yet", row.ID).WithFix("publish it first")
	}
	last := posts[0]
	for _, p := range posts {
		if p.Seq > last.Seq {
			last = p
		}
	}
	author := spec.AuthorOwner
	if row.Author == spec.AuthorAgent {
		author = access.AgentLabel(row.Agent)
	}
	snap := Snapshot{Content: spec.CopyContent{Title: row.Title, Kind: KindPost, Author: author, Version: last.Seq,
		Summary: last.Summary, Post: postView(last)}}
	for _, at := range last.Attachments {
		if at.File != nil {
			snap.Files = append(snap.Files, *at.File)
		}
	}
	return snap, nil
}
