package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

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
	case permissiondomain.Unseen:
		return Snapshot{}, permission.NotFound(id)
	case permissiondomain.Ask:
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
	author := permissiondomain.AuthorOwner
	if row.Author == permissiondomain.AuthorAgent {
		author = accessdomain.AgentLabel(row.Agent)
	}
	snap := Snapshot{Title: row.Title, Kind: librarydomain.KindPost, Author: author, Version: last.Seq,
		Summary: last.Summary, Post: postView(last)}
	files, err := s.postFiles(ctx, row.Owner, last)
	snap.Files = files
	return snap, err
}

// postFiles are every file a post uses: attached ones and those a filled
// template refers to.
func (s *Service) postFiles(ctx context.Context, owner kernel.OwnerID, p Post) ([]media.FileRef, error) {
	var out []media.FileRef
	for _, at := range p.Attachments {
		if at.File != nil {
			out = append(out, *at.File)
			continue
		}
		tc, err := s.templates.Check(ctx, owner, at.Template, at.Version, at.Data)
		if err != nil {
			return nil, err
		}
		out = append(out, tc.Files...)
	}
	return out, nil
}
