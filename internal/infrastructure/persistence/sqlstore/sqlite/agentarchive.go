package sqlite

// This file is the source of postgres/agentarchive.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (r *repo) SaveAgentArchive(ctx context.Context, owner kernel.OwnerID, id string, a library.AgentArchive) error {
	return wrap(r.q.SaveAgentArchive(ctx, db.SaveAgentArchiveParams{OwnerID: string(owner), ArtifactID: id, Agent: a.Agent,
		ArchivedAt: ms(a.At), WasStatus: a.Was}), "save who archived it")
}

func (r *repo) GetAgentArchive(ctx context.Context, owner kernel.OwnerID, id string) (*library.AgentArchive, error) {
	a, err := r.q.GetAgentArchive(ctx, db.GetAgentArchiveParams{OwnerID: string(owner), ArtifactID: id})
	err = notFound(err, "agent's archive")
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &library.AgentArchive{Agent: a.Agent, At: tm(a.ArchivedAt), Was: a.WasStatus}
	if a.SeenAt != 0 {
		out.SeenAt = tm(a.SeenAt)
	}
	return out, nil
}

func (r *repo) EndAgentArchive(ctx context.Context, owner kernel.OwnerID, id string) error {
	return wrap(r.q.EndAgentArchive(ctx, db.EndAgentArchiveParams{OwnerID: string(owner), ArtifactID: id}), "forget who archived it")
}

func (r *repo) SeeAgentArchive(ctx context.Context, owner kernel.OwnerID, seen library.SeenArchive, at time.Time) error {
	return wrap(r.q.SeeAgentArchive(ctx, db.SeeAgentArchiveParams{OwnerID: string(owner), ArtifactID: seen.ID, ArchivedAt: ms(seen.ArchivedAt),
		SeenAt: ms(at)}), "mark an archived artifact seen")
}

func (r *repo) AgentsArchiveOthers(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	on, err := r.q.AgentsArchiveOthers(ctx, string(owner))
	err = notFound(err, "retention")
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return on, err
}

func (r *repo) SetAgentsArchiveOthers(ctx context.Context, owner kernel.OwnerID, on bool, at time.Time) error {
	return wrap(r.q.SetAgentsArchiveOthers(ctx, db.SetAgentsArchiveOthersParams{OwnerID: string(owner), Allowed: on, UpdatedAt: ms(at)}),
		"set agents archive others")
}

func (r *repo) MarkUnsent(ctx context.Context, owner kernel.OwnerID, id, clientID string, at time.Time) error {
	return wrap(r.q.MarkUnsent(ctx, db.MarkUnsentParams{OwnerID: string(owner), ArtifactID: id, ClientID: clientID, MarkedAt: ms(at)}),
		"mark unsent words")
}

func (r *repo) ClearUnsent(ctx context.Context, owner kernel.OwnerID, id, clientID string) error {
	return wrap(r.q.ClearUnsent(ctx, db.ClearUnsentParams{OwnerID: string(owner), ArtifactID: id, ClientID: clientID}), "clear unsent words")
}

func (r *repo) UnsentSince(ctx context.Context, owner kernel.OwnerID, id string, since time.Time) (bool, error) {
	n, err := r.q.UnsentSince(ctx, db.UnsentSinceParams{OwnerID: string(owner), ArtifactID: id, Since: ms(since)})
	return n > 0, wrap(err, "look for unsent words")
}

func (r *repo) ShareRequestWaits(ctx context.Context, owner kernel.OwnerID, id string, deniedAfter time.Time) (bool, error) {
	n, err := r.q.ShareRequestWaits(ctx, db.ShareRequestWaitsParams{OwnerID: string(owner), ArtifactID: id, DeniedAfter: ms(deniedAfter)})
	return n > 0, wrap(err, "look for a waiting share request")
}
