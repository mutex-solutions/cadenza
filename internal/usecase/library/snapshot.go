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

// Snapshot is one published version of one of the owner's artifacts; a
// version of 0 is the latest.
func (s *Service) Snapshot(ctx context.Context, owner kernel.OwnerID, id string, version int) (Snapshot, error) {
	if version < 0 {
		return Snapshot{}, kernel.Invalid("a version is 0 or more, got %d", version).
			WithFix("pass a published version, or 0 for the latest")
	}
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return Snapshot{}, kernel.NotFound("artifact %s not found", id)
	}
	if err != nil {
		return Snapshot{}, err
	}
	return s.snapshot(ctx, row, version)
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
	snap, err := s.snapshot(ctx, row, 0)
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

func (s *Service) snapshot(ctx context.Context, row *ThreadRow, version int) (Snapshot, error) {
	all, err := s.store.ListPosts(ctx, row.Owner, row.ID)
	if err != nil {
		return Snapshot{}, err
	}
	// A decision version is a question, not the artifact's content: sharing
	// skips it (round 1 #15).
	posts := all[:0:0]
	for _, p := range all {
		if !isDecision(p) {
			posts = append(posts, p)
		}
	}
	if len(posts) == 0 {
		// A decision artifact is its decision: share that.
		posts = all
	}
	if len(posts) == 0 {
		return Snapshot{}, kernel.Conflict("there's nothing to share yet: this artifact only holds a question").
			WithFix("share it once the agent shows its work in it")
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
	title := row.Title
	if chosen.Seq != latest.Seq && chosen.Title != "" {
		title = chosen.Title
	}
	snap := Snapshot{Title: title, Kind: librarydomain.KindPost, Author: author, Version: chosen.Seq,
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

// isDecision reports whether p is a standalone question's decision version.
func isDecision(p Post) bool {
	return len(p.Attachments) == 1 && p.Attachments[0].Template == DecisionTemplate
}
