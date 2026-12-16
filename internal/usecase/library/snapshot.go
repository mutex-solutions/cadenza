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

// Snapshot is one published version of one of the owner's artifacts, or the
// latest when no version is given.
func (s *Service) Snapshot(ctx context.Context, owner kernel.OwnerID, id string, version ...int) (Snapshot, error) {
	v, err := requestedVersion(version)
	if err != nil {
		return Snapshot{}, err
	}
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return Snapshot{}, kernel.NotFound("artifact %s not found", id)
	}
	if err != nil {
		return Snapshot{}, err
	}
	return s.snapshot(ctx, row, v)
}

// AgentSnapshot is Snapshot for an agent, through the permission check:
// hidden or missing is "not found", listed but unreadable is refused. Own
// says whether it may publish it without asking.
func (s *Service) AgentSnapshot(ctx context.Context, a Actor, id string, version ...int) (Snapshot, error) {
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
	v, err := requestedVersion(version)
	if err != nil {
		return Snapshot{}, err
	}
	snap, err := s.snapshot(ctx, row, v)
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

// requestedVersion turns the optional version argument into a positive
// version, or 0 for the latest.
func requestedVersion(version []int) (int, error) {
	switch len(version) {
	case 0:
		return 0, nil
	case 1:
		if version[0] < 0 {
			return 0, kernel.Invalid("a version is 0 or more, got %d", version[0]).
				WithFix("pass a published version, or leave it out for the latest")
		}
		return version[0], nil
	default:
		return 0, kernel.Invalid("pass at most one version")
	}
}

func (s *Service) snapshot(ctx context.Context, row *ThreadRow, version int) (Snapshot, error) {
	posts, err := s.store.ListPosts(ctx, row.Owner, row.ID)
	if err != nil {
		return Snapshot{}, err
	}
	if len(posts) == 0 {
		return Snapshot{}, kernel.Conflict("artifact %s has no published version yet", row.ID).WithFix("publish it first")
	}
	latest := posts[0]
	for _, p := range posts {
		if p.Seq > latest.Seq {
			latest = p
		}
	}
	chosen := latest
	if version != 0 {
		found := false
		for _, p := range posts {
			if p.Seq == version {
				chosen, found = p, true
				break
			}
		}
		if !found {
			return Snapshot{}, kernel.Invalid("artifact %s has no version %d", row.ID, version).
				WithFix("pick a published version from 1 to %d", latest.Seq)
		}
	}
	author := permissiondomain.AuthorOwner
	if row.Author == permissiondomain.AuthorAgent {
		author = accessdomain.AgentLabel(row.Agent)
	}
	snap := Snapshot{Title: row.Title, Kind: librarydomain.KindPost, Author: author, Version: chosen.Seq,
		Summary: chosen.Summary, Post: postView(chosen)}
	files, err := s.postFiles(ctx, row.Owner, chosen)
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
