package sqlite

// This file is the source of postgres/permission.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

type permissionStore struct {
	*repo
	s *Store
}

func (a permissionStore) InTx(ctx context.Context, fn func(permission.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

// Permission returns the store for package permission.
func (s *Store) Permission() permission.Store { return permissionStore{s.base(), s} }

var _ permission.Repo = (*repo)(nil)

// Kinds of row PolicyRows returns.
const (
	policyLevel   = "level"
	policySetting = "setting"
	policyGrant   = "grant"
)

func (r *repo) PolicyFor(ctx context.Context, v permissiondomain.Viewer, artifactID string) (permissiondomain.Level, []permissiondomain.Setting, []permissiondomain.Grant, error) {
	rows, err := r.q.PolicyRows(ctx, db.PolicyRowsParams{OwnerID: string(v.Owner), ArtifactID: artifactID,
		SessionID: v.SessionID, MachineID: v.MachineID})
	if err != nil {
		return 0, nil, nil, wrap(err, "load access policy")
	}
	level := permissiondomain.DefaultLevel
	var settings []permissiondomain.Setting
	var grants []permissiondomain.Grant
	for _, x := range rows {
		switch x.Kind {
		case policyLevel:
			level = permissiondomain.Level(x.Num)
		case policySetting:
			s, err := toSetting(db.ArtifactAccess{ArtifactID: x.ArtifactID, Rule: x.Rule, MachineID: x.Subject, Hidden: x.Num})
			if err != nil {
				return 0, nil, nil, err
			}
			settings = append(settings, s)
		case policyGrant:
			grants = append(grants, toGrant(db.Grant{ID: x.ID, OwnerID: string(v.Owner), ArtifactID: x.ArtifactID, Scope: x.Rule,
				SubjectID: x.Subject, Origin: x.Origin, RequestID: x.RequestID, CreatedAt: x.Num}))
		}
	}
	return level, settings, grants, nil
}

func (r *repo) GetLevel(ctx context.Context, owner kernel.OwnerID) (permissiondomain.Level, error) {
	l, err := r.q.GetLevel(ctx, string(owner))
	if err := notFound(err, "access level"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return permissiondomain.DefaultLevel, nil
		}
		return 0, err
	}
	return permissiondomain.Level(l), nil
}

func (r *repo) SetLevel(ctx context.Context, owner kernel.OwnerID, l permissiondomain.Level, at time.Time) error {
	return wrap(r.q.SetLevel(ctx, db.SetLevelParams{OwnerID: string(owner), Level: int64(l), UpdatedAt: ms(at)}), "set access level")
}

// toSetting reads a stored setting; a rule storage can't parse is an error,
// never a wider rule.
func toSetting(x db.ArtifactAccess) (permissiondomain.Setting, error) {
	rule, err := permissiondomain.NewRule(x.Rule, x.MachineID)
	if err != nil {
		return permissiondomain.Setting{}, kernel.Internal(err, "stored rule of %s", x.ArtifactID)
	}
	return permissiondomain.Setting{ArtifactID: x.ArtifactID, Rule: rule, Hidden: x.Hidden != 0, UpdatedAt: tm(x.UpdatedAt)}, nil
}

func (r *repo) GetArtifactSetting(ctx context.Context, owner kernel.OwnerID, artifactID string) (permissiondomain.Setting, error) {
	x, err := r.q.GetArtifactAccess(ctx, db.GetArtifactAccessParams{OwnerID: string(owner), ArtifactID: artifactID})
	if err := notFound(err, "artifact access"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return permissiondomain.Setting{ArtifactID: artifactID}, nil
		}
		return permissiondomain.Setting{}, err
	}
	return toSetting(x)
}

func (r *repo) SaveArtifactSetting(ctx context.Context, owner kernel.OwnerID, s permissiondomain.Setting) error {
	if s.IsDefault() {
		return wrap(r.q.DeleteArtifactAccess(ctx, db.DeleteArtifactAccessParams{OwnerID: string(owner), ArtifactID: s.ArtifactID}),
			"reset artifact access")
	}
	var hidden int64
	if s.Hidden {
		hidden = 1
	}
	return wrap(r.q.SaveArtifactAccess(ctx, db.SaveArtifactAccessParams{OwnerID: string(owner), ArtifactID: s.ArtifactID,
		Rule: s.Rule.Kind(), MachineID: s.Rule.MachineID(), Hidden: hidden, UpdatedAt: ms(s.UpdatedAt)}), "save artifact access")
}

func toGrant(g db.Grant) permissiondomain.Grant {
	return permissiondomain.Grant{ID: g.ID, Owner: kernel.OwnerID(g.OwnerID), ArtifactID: g.ArtifactID, Scope: g.Scope,
		SubjectID: g.SubjectID, Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: tm(g.CreatedAt)}
}

func (r *repo) CreateGrant(ctx context.Context, g *permissiondomain.Grant) error {
	n, err := r.q.CreateGrant(ctx, db.CreateGrantParams{ID: g.ID, OwnerID: string(g.Owner), ArtifactID: g.ArtifactID, Scope: g.Scope,
		SubjectID: g.SubjectID, Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: ms(g.CreatedAt)})
	if err != nil {
		return wrap(err, "create grant")
	}
	if n == 0 {
		return kernel.Conflict("that %s can already read %s", g.Scope, g.ArtifactID)
	}
	if g.Origin == permissiondomain.OriginReply && g.ReplyID != "" {
		return r.linkReplyGrant(ctx, g.Owner, g.ReplyID, g.ID)
	}
	return nil
}

// GrantForReply stores g for a reply, or links the reply to the matching
// grant when one already exists from another reply. It reports whether a
// grant row was created.
func (r *repo) GrantForReply(ctx context.Context, g *permissiondomain.Grant) (bool, error) {
	err := r.CreateGrant(ctx, g)
	if err == nil {
		return true, nil
	}
	if !kernel.Is(err, kernel.KindConflict) {
		return false, err
	}
	existing, err := r.q.GrantBySubject(ctx, db.GrantBySubjectParams{OwnerID: string(g.Owner), ArtifactID: g.ArtifactID,
		Scope: g.Scope, SubjectID: g.SubjectID})
	if err != nil {
		return false, wrap(err, "find the existing grant")
	}
	// A grant from another reply is shared with this reply; a direct or
	// requested grant belongs to nobody's reply and stays when one is taken
	// back.
	if existing.Origin == permissiondomain.OriginReply {
		if err := r.linkReplyGrant(ctx, g.Owner, g.ReplyID, existing.ID); err != nil {
			return false, err
		}
	}
	return false, nil
}

func (r *repo) linkReplyGrant(ctx context.Context, owner kernel.OwnerID, replyID, grantID string) error {
	return wrap(r.q.LinkReplyGrant(ctx, db.LinkReplyGrantParams{OwnerID: string(owner), ReplyID: replyID, GrantID: grantID}),
		"link the reply's grant")
}

func (r *repo) GetGrant(ctx context.Context, owner kernel.OwnerID, id string) (*permissiondomain.Grant, error) {
	g, err := r.q.GetGrant(ctx, db.GetGrantParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "grant"); err != nil {
		return nil, err
	}
	out := toGrant(g)
	return &out, nil
}

func (r *repo) DeleteGrant(ctx context.Context, owner kernel.OwnerID, id string) error {
	if err := r.q.DeleteGrantReplyLinks(ctx, db.DeleteGrantReplyLinksParams{OwnerID: string(owner), GrantID: id}); err != nil {
		return wrap(err, "delete grant reply links")
	}
	return wrap(r.q.DeleteGrant(ctx, db.DeleteGrantParams{OwnerID: string(owner), ID: id}), "delete grant")
}

// DeleteReplyGrants removes one reply's link to its grants, deletes the
// grants no other reply still needs, and returns those removed, in the
// reply's take-back transaction.
func (r *repo) DeleteReplyGrants(ctx context.Context, owner kernel.OwnerID, replyID string) ([]permissiondomain.Grant, error) {
	rows, err := r.q.ReplyGrantsFor(ctx, db.ReplyGrantsForParams{OwnerID: string(owner), ReplyID: replyID})
	if err != nil {
		return nil, wrap(err, "list the reply's grants")
	}
	if err := r.q.DeleteReplyGrantLinks(ctx, db.DeleteReplyGrantLinksParams{OwnerID: string(owner), ReplyID: replyID}); err != nil {
		return nil, wrap(err, "remove the reply's grant links")
	}
	out := make([]permissiondomain.Grant, 0, len(rows))
	for _, g := range rows {
		left, err := r.q.GrantReplyLinkCount(ctx, db.GrantReplyLinkCountParams{OwnerID: string(owner), GrantID: g.ID})
		if err != nil {
			return nil, wrap(err, "count the grant's replies")
		}
		if left > 0 {
			continue
		}
		if err := r.q.DeleteGrant(ctx, db.DeleteGrantParams{OwnerID: string(owner), ID: g.ID}); err != nil {
			return nil, wrap(err, "remove the reply's grant")
		}
		out = append(out, toGrant(g))
	}
	return out, nil
}

func (r *repo) ListGrants(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]permissiondomain.Grant, error) {
	gs, err := r.q.ListGrants(ctx, db.ListGrantsParams{OwnerID: string(owner), ArtifactID: artifactID})
	if err != nil {
		return nil, wrap(err, "list grants")
	}
	out := make([]permissiondomain.Grant, 0, len(gs))
	for _, g := range gs {
		out = append(out, toGrant(g))
	}
	return out, nil
}

func toRequest(x db.AccessRequest) *permission.Request {
	return &permission.Request{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), ArtifactID: x.ArtifactID, SessionID: x.SessionID,
		MachineID: x.MachineID, Reason: x.Reason, Status: x.Status, CreatedAt: tm(x.CreatedAt), ExpiresAt: tm(x.ExpiresAt),
		DecidedAt: nullTime(x.DecidedAt)}
}

func (r *repo) CreateRequest(ctx context.Context, x *permission.Request) error {
	err := r.q.CreateAccessRequest(ctx, db.CreateAccessRequestParams{ID: x.ID, OwnerID: string(x.Owner), ArtifactID: x.ArtifactID,
		SessionID: x.SessionID, MachineID: x.MachineID, Reason: x.Reason, Status: x.Status, CreatedAt: ms(x.CreatedAt),
		ExpiresAt: ms(x.ExpiresAt), DecidedAt: nullMS(x.DecidedAt)})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("an open request for %s exists", x.ArtifactID)
	}
	return wrap(err, "create access request")
}

// SessionLive is true for a session that isn't revoked on a machine that
// isn't removed.
func (r *repo) SessionLive(ctx context.Context, owner kernel.OwnerID, sessionID string) (bool, error) {
	n, err := r.q.CountLiveSessions(ctx, db.CountLiveSessionsParams{OwnerID: string(owner), SessionID: sessionID})
	return n > 0, wrap(err, "check the session")
}

func (r *repo) SubjectLive(ctx context.Context, owner kernel.OwnerID, scope, id string) (bool, error) {
	switch scope {
	case permissiondomain.ScopeSession:
		err := r.q.LockSessionRequests(ctx, db.LockSessionRequestsParams{OwnerID: string(owner), SessionID: id})
		if err != nil {
			return false, wrap(err, "lock the session's requests")
		}
		return r.SessionLive(ctx, owner, id)
	case permissiondomain.ScopeMachine:
		if err := r.q.LockMachineRequests(ctx, db.LockMachineRequestsParams{OwnerID: string(owner), MachineID: id}); err != nil {
			return false, wrap(err, "lock the machine's requests")
		}
		n, err := r.q.CountLiveMachines(ctx, db.CountLiveMachinesParams{OwnerID: string(owner), MachineID: id})
		return n > 0, wrap(err, "check the machine")
	}
	return false, kernel.Invalid("unknown scope %q", scope)
}

// LockArtifact locks the artifact's thread row; a missing row reports
// whether the artifact was deleted.
func (r *repo) LockArtifact(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error) {
	n, err := r.q.LockThread(ctx, db.LockThreadParams{OwnerID: string(owner), ID: artifactID})
	if err != nil {
		return false, wrap(err, "lock the artifact")
	}
	if n > 0 {
		return false, nil
	}
	return r.WasDeleted(ctx, owner, artifactID)
}

func (r *repo) LockRequests(ctx context.Context, owner kernel.OwnerID, machineID string) error {
	return wrap(r.q.LockRequests(ctx, db.LockRequestsParams{OwnerID: string(owner), MachineID: machineID}), "lock the machine's requests")
}

func (r *repo) GetRequest(ctx context.Context, owner kernel.OwnerID, id string) (*permission.Request, error) {
	x, err := r.q.GetAccessRequest(ctx, db.GetAccessRequestParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "access request"); err != nil {
		return nil, err
	}
	return toRequest(x), nil
}

func (r *repo) UpdateRequest(ctx context.Context, x *permission.Request) error {
	n, err := r.q.UpdateAccessRequest(ctx, db.UpdateAccessRequestParams{Status: x.Status, DecidedAt: nullMS(x.DecidedAt),
		OwnerID: string(x.Owner), ID: x.ID})
	if err != nil {
		return wrap(err, "update access request")
	}
	if n == 0 {
		return kernel.Conflict("the request was answered or closed meanwhile").WithFix("reload the requests")
	}
	return nil
}

func (r *repo) ReopenRequest(ctx context.Context, x *permission.Request, was string) error {
	n, err := r.q.ReopenAccessRequest(ctx, db.ReopenAccessRequestParams{OwnerID: string(x.Owner), ID: x.ID, Status: was})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("this session asked again since").WithFix("answer its newer request")
	}
	if err != nil {
		return wrap(err, "reopen access request")
	}
	if n == 0 {
		return kernel.Conflict("the request changed meanwhile").WithFix("reload the requests")
	}
	return nil
}

func (r *repo) OpenRequest(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string) (*permission.Request, error) {
	x, err := r.q.OpenAccessRequest(ctx, db.OpenAccessRequestParams{OwnerID: string(owner), SessionID: sessionID, ArtifactID: artifactID})
	if err := notFound(err, "access request"); err != nil {
		return nil, err
	}
	return toRequest(x), nil
}

func (r *repo) DeniedRequest(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string) (*permission.Request, error) {
	x, err := r.q.DeniedAccessRequest(ctx, db.DeniedAccessRequestParams{OwnerID: string(owner), SessionID: sessionID, ArtifactID: artifactID})
	if err := notFound(err, "access request"); err != nil {
		return nil, err
	}
	return toRequest(x), nil
}

func (r *repo) ForgetDenials(ctx context.Context, owner kernel.OwnerID, artifactID string) error {
	return wrap(r.q.ForgetDeniedRequests(ctx, db.ForgetDeniedRequestsParams{OwnerID: string(owner), ArtifactID: artifactID}), "forget denied requests")
}

func (r *repo) SetRequestReason(ctx context.Context, x *permission.Request) error {
	return wrap(r.q.SetAccessRequestReason(ctx, db.SetAccessRequestReasonParams{Reason: x.Reason, OwnerID: string(x.Owner), ID: x.ID}),
		"set the request's reason")
}

func (r *repo) CountOpenRequests(ctx context.Context, owner kernel.OwnerID, sessionID, machineID string, now time.Time) (int, int, error) {
	c, err := r.q.CountOpenAccessRequests(ctx, db.CountOpenAccessRequestsParams{OwnerID: string(owner), SessionID: sessionID,
		MachineID: machineID, Now: ms(now)})
	if err != nil {
		return 0, 0, wrap(err, "count access requests")
	}
	return int(c.ForSession), int(c.ForMachine), nil
}

func (r *repo) ListOpenRequests(ctx context.Context, owner kernel.OwnerID, now time.Time) ([]permission.RequestRow, error) {
	xs, err := r.q.ListOpenAccessRequests(ctx, db.ListOpenAccessRequestsParams{OwnerID: string(owner), Now: ms(now)})
	if err != nil {
		return nil, wrap(err, "list access requests")
	}
	out := make([]permission.RequestRow, 0, len(xs))
	for _, x := range xs {
		req := toRequest(db.AccessRequest{ID: x.ID, OwnerID: x.OwnerID, ArtifactID: x.ArtifactID, SessionID: x.SessionID,
			MachineID: x.MachineID, Reason: x.Reason, Status: x.Status, CreatedAt: x.CreatedAt, ExpiresAt: x.ExpiresAt, DecidedAt: x.DecidedAt})
		row := permission.RequestRow{Request: *req}
		if x.DeniedAt > 0 {
			row.DeniedAt = tm(x.DeniedAt)
		}
		out = append(out, row)
	}
	return out, nil
}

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
// go and its open requests close, in the revoke's transaction.
func (r *repo) EndSessionAccess(ctx context.Context, owner kernel.OwnerID, sessionID string) ([]access.EndedAccess, error) {
	if err := r.q.LockSessionRequests(ctx, db.LockSessionRequestsParams{OwnerID: string(owner), SessionID: sessionID}); err != nil {
		return nil, wrap(err, "lock the session's requests")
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
	return out, nil
}

// EndMachineAccess is part of the access store: a removed machine's grants
// and its sessions' go, its open requests close, and artifact rules naming it
// become owner-only (keeping Hidden), in the removal's transaction (which
// holds the machine's request lock).
func (r *repo) EndMachineAccess(ctx context.Context, owner kernel.OwnerID, machineID string) ([]access.EndedAccess, error) {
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
	return out, nil
}

// FileThreads is part of the library's store: a page of the threads a file belongs to.
func (r *repo) FileThreads(ctx context.Context, owner kernel.OwnerID, sha256, after string, limit int) ([]library.Thread, error) {
	xs, err := r.q.ThreadsWithFile(ctx, db.ThreadsWithFileParams{OwnerID: string(owner), Sha256: sha256, After: after, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "find a file's threads")
	}
	out := make([]library.Thread, 0, len(xs))
	for _, x := range xs {
		out = append(out, library.Thread{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), SessionID: x.SessionID, MachineID: x.MachineID,
			Author: x.Author, Unpublished: x.Unpublished})
	}
	return out, nil
}
