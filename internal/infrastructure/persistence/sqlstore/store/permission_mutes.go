package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

func toMute(m db.Mute) permission.Mute {
	return permission.Mute{ID: m.ID, Owner: kernel.OwnerID(m.OwnerID), Scope: m.Scope, SubjectID: m.SubjectID, CreatedAt: tm(m.CreatedAt)}
}

func (r *repo) CreateMute(ctx context.Context, m *permission.Mute) error {
	return wrap(r.q.CreateMute(ctx, db.CreateMuteParams{ID: m.ID, OwnerID: string(m.Owner), Scope: m.Scope, SubjectID: m.SubjectID,
		CreatedAt: ms(m.CreatedAt)}), "create mute")
}

func (r *repo) DeleteMute(ctx context.Context, owner kernel.OwnerID, id string) error {
	return wrap(r.q.DeleteMute(ctx, db.DeleteMuteParams{OwnerID: string(owner), ID: id}), "delete mute")
}

func (r *repo) GetMute(ctx context.Context, owner kernel.OwnerID, id string) (*permission.Mute, error) {
	m, err := r.q.GetMute(ctx, db.GetMuteParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "mute"); err != nil {
		return nil, err
	}
	out := toMute(m)
	return &out, nil
}

func (r *repo) ListMutes(ctx context.Context, owner kernel.OwnerID) ([]permission.Mute, error) {
	ms, err := r.q.ListMutes(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list mutes")
	}
	out := make([]permission.Mute, 0, len(ms))
	for _, m := range ms {
		out = append(out, toMute(m))
	}
	return out, nil
}

func (r *repo) Muted(ctx context.Context, owner kernel.OwnerID, sessionID, machineID string) (bool, error) {
	n, err := r.q.CountMutes(ctx, db.CountMutesParams{OwnerID: string(owner), SessionID: sessionID, MachineID: machineID})
	return n > 0, wrap(err, "check mutes")
}

// EndSessionAccess is part of the access store: a revoked session's grants
// go and its open access requests and publish requests close, in the
// revoke's transaction.
func (r *repo) EndSessionAccess(ctx context.Context, owner kernel.OwnerID, sessionID string, at time.Time) ([]access.EndedAccess, error) {
	if err := r.q.LockSessionRequests(ctx, db.LockSessionRequestsParams{OwnerID: string(owner), SessionID: sessionID}); err != nil {
		return nil, wrap(err, "lock the session's requests")
	}
	if n, err := r.lockSessionArtifacts(ctx, owner, sessionID); err != nil || n == 0 {
		return nil, err
	}
	grants, err := r.q.SessionGrants(ctx, db.SessionGrantsParams{OwnerID: string(owner), SessionID: sessionID})
	if err != nil {
		return nil, wrap(err, "list the session's grants")
	}
	reqs, err := r.q.SessionOpenRequests(ctx, db.SessionOpenRequestsParams{OwnerID: string(owner), SessionID: sessionID})
	if err != nil {
		return nil, wrap(err, "list the session's requests")
	}
	if err := r.q.DeleteSessionGrants(ctx, db.DeleteSessionGrantsParams{OwnerID: string(owner), SessionID: sessionID}); err != nil {
		return nil, wrap(err, "remove the session's grants")
	}
	for _, g := range grants {
		if err := r.q.DeleteGrantReplyLinks(ctx, db.DeleteGrantReplyLinksParams{OwnerID: string(owner), GrantID: g.ID}); err != nil {
			return nil, wrap(err, "remove the session's grant reply links")
		}
	}
	if err := r.q.CloseSessionRequests(ctx, db.CloseSessionRequestsParams{OwnerID: string(owner), SessionID: sessionID}); err != nil {
		return nil, wrap(err, "close the session's requests")
	}
	out := make([]access.EndedAccess, 0, len(grants)+len(reqs))
	for _, g := range grants {
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventAccessRevoked, ArtifactID: g.ArtifactID, RefID: g.ID, SessionID: sessionID})
	}
	for _, q := range reqs {
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventAccessDecided, ArtifactID: q.ArtifactID, RefID: q.ID, SessionID: sessionID})
	}
	asked, err := r.closeSessionAsks(ctx, owner, sessionID, at)
	return append(out, asked...), err
}

// EndMachineAccess is part of the access store: a removed machine's grants
// and its sessions' go, its open questions, access requests and publish
// requests close, and artifact rules naming it
// become owner-only (keeping Hidden), in the removal's transaction (which
// holds the machine's request lock).
func (r *repo) EndMachineAccess(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) ([]access.EndedAccess, error) {
	if err := r.lockMachineArtifacts(ctx, owner, machineID); err != nil {
		return nil, err
	}
	grants, err := r.q.MachineGrants(ctx, db.MachineGrantsParams{OwnerID: string(owner), MachineID: machineID})
	if err != nil {
		return nil, wrap(err, "list the machine's grants")
	}
	reqs, err := r.q.MachineOpenRequests(ctx, db.MachineOpenRequestsParams{OwnerID: string(owner), MachineID: machineID})
	if err != nil {
		return nil, wrap(err, "list the machine's requests")
	}
	rules, err := r.q.MachineRules(ctx, db.MachineRulesParams{OwnerID: string(owner), MachineID: machineID})
	if err != nil {
		return nil, wrap(err, "list the machine's rules")
	}
	if err := r.q.DeleteMachineGrants(ctx, db.DeleteMachineGrantsParams{OwnerID: string(owner), MachineID: machineID}); err != nil {
		return nil, wrap(err, "remove the machine's grants")
	}
	for _, g := range grants {
		if err := r.q.DeleteGrantReplyLinks(ctx, db.DeleteGrantReplyLinksParams{OwnerID: string(owner), GrantID: g.ID}); err != nil {
			return nil, wrap(err, "remove the machine's grant reply links")
		}
	}
	if err := r.q.CloseMachineRequests(ctx, db.CloseMachineRequestsParams{OwnerID: string(owner), MachineID: machineID}); err != nil {
		return nil, wrap(err, "close the machine's requests")
	}
	if err := r.q.CloseMachineRules(ctx, db.CloseMachineRulesParams{OwnerID: string(owner), MachineID: machineID}); err != nil {
		return nil, wrap(err, "close the machine's rules")
	}
	out := make([]access.EndedAccess, 0, len(grants)+len(reqs)+len(rules))
	for _, g := range grants {
		e := access.EndedAccess{Kind: eventlogdomain.EventAccessRevoked, ArtifactID: g.ArtifactID, RefID: g.ID}
		if g.Scope == permissiondomain.ScopeSession {
			e.SessionID = g.SubjectID
		}
		out = append(out, e)
	}
	for _, q := range reqs {
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventAccessDecided, ArtifactID: q.ArtifactID, RefID: q.ID, SessionID: q.SessionID})
	}
	for _, rule := range rules {
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventAccessChanged, ArtifactID: rule, RefID: rule})
	}
	asked, err := r.closeMachineAsks(ctx, owner, machineID, at)
	return append(out, asked...), err
}
