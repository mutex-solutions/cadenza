package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxListed is how many artifacts an agent's list shows, newest change first.
const maxListed = 200

// Artifacts lists what the agent may see exists: the newest maxListed listed
// artifacts, marked read or ask, never content. Hidden ones are not read at
// all; the policy then decides each of the others.
func (s *Service) Artifacts(ctx context.Context, a Actor) (ArtifactList, error) {
	rows, err := s.store.AgentList(ctx, a.viewer(), maxListed)
	if err != nil {
		return ArtifactList{}, err
	}
	if a.Originals {
		return s.withOriginals(ctx, a, rows)
	}
	p, err := s.policy(ctx, a, rowIDs(rows)...)
	if err != nil {
		return ArtifactList{}, err
	}
	return listed(p, rows), nil
}

// listed is what the policy's viewer sees of rows.
func listed(p *permissiondomain.Policy, rows []ThreadRow) ArtifactList {
	out := ArtifactList{Artifacts: make([]ArtifactEntry, 0, len(rows))}
	for i := range rows {
		if d := p.Decide(rows[i].Artifact()); d != permissiondomain.Unseen {
			out.Artifacts = append(out.Artifacts, entry(rows[i], d))
		}
	}
	return out
}

// entry is a listed artifact as an agent sees it.
func entry(r ThreadRow, d permissiondomain.Decision) ArtifactEntry {
	e := ArtifactEntry{ID: r.ID, Title: r.Title, Author: r.Author, UpdatedAt: kernel.Millis(r.UpdatedAt), Access: AccessAsk,
		Kind: r.Kind, Version: r.LatestVersion}
	if r.Author == permissiondomain.AuthorAgent {
		e.Agent, e.Machine = r.Agent, r.MachineName
	}
	if d == permissiondomain.Read {
		e.Access = AccessRead
	}
	return e
}
