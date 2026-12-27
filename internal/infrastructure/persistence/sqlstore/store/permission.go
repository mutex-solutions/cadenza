package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

type permissionStore struct {
	permission.Repo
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
	policyRefused = "refused"
)

func (r *repo) policyRows(ctx context.Context, v permissiondomain.Viewer, id string) ([]db.AllPolicyRowsRow, error) {
	if id == "" {
		return r.q.AllPolicyRows(ctx, db.AllPolicyRowsParams{OwnerID: string(v.Owner), SessionID: v.SessionID, MachineID: v.MachineID})
	}
	one, err := r.q.PolicyRows(ctx, db.PolicyRowsParams{OwnerID: string(v.Owner), ArtifactID: id, SessionID: v.SessionID, MachineID: v.MachineID})
	rows := make([]db.AllPolicyRowsRow, len(one))
	for i, row := range one {
		rows[i] = db.AllPolicyRowsRow(row)
	}
	return rows, err
}

func (r *repo) PolicyFor(ctx context.Context, v permissiondomain.Viewer, artifactID string) (permissiondomain.PolicyData, error) {
	rows, err := r.policyRows(ctx, v, artifactID)
	if err != nil {
		return permissiondomain.PolicyData{}, wrap(err, "load access policy")
	}
	d := permissiondomain.PolicyData{Level: permissiondomain.DefaultLevel, AgentsEdit: permissiondomain.AgentsEditOwn}
	for _, x := range rows {
		switch x.Kind {
		case policyLevel:
			d.Level, d.AgentsEdit = permissiondomain.Level(x.Num), permissiondomain.AgentsEdit(x.Rule)
		case policySetting:
			s, err := toSetting(db.ArtifactAccess{ArtifactID: x.ArtifactID, Rule: x.Rule, MachineID: x.Subject, Hidden: x.Num})
			if err != nil {
				return permissiondomain.PolicyData{}, err
			}
			d.Settings = append(d.Settings, s)
		case policyGrant:
			d.Grants = append(d.Grants, toGrant(db.Grant{ID: x.ID, OwnerID: string(v.Owner), ArtifactID: x.ArtifactID, Scope: x.Rule,
				SubjectID: x.Subject, Origin: x.Origin, RequestID: x.RequestID, CreatedAt: x.Num, CanEdit: x.CanEdit != 0}))
		case policyRefused:
			d.Refused = append(d.Refused, permissiondomain.Refusal{ArtifactID: x.ArtifactID, SessionID: x.Subject})
		}
	}
	return d, nil
}

// SessionPolicy is the policy of one live session for one artifact; nil,
// which allows nothing, when the session ended or its machine was removed.
func (r *repo) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, usedSince time.Time) (*permissiondomain.Policy, error) {
	machine, err := r.q.LiveSessionMachine(ctx, db.LiveSessionMachineParams{OwnerID: string(owner), SessionID: sessionID, Since: ms(usedSince)})
	if err := notFound(err, "agent session"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return nil, nil
		}
		return nil, err
	}
	v := permissiondomain.Viewer{Owner: owner, MachineID: machine, SessionID: sessionID}
	d, err := r.PolicyFor(ctx, v, artifactID)
	if err != nil {
		return nil, err
	}
	return permissiondomain.NewPolicy(v, d), nil
}

// SessionLiveSince reports whether a session is live and was used after
// usedSince.
func (r *repo) SessionLiveSince(ctx context.Context, owner kernel.OwnerID, sessionID string, usedSince time.Time) (bool, error) {
	_, err := r.q.LiveSessionMachine(ctx, db.LiveSessionMachineParams{OwnerID: string(owner), SessionID: sessionID, Since: ms(usedSince)})
	if err = notFound(err, "agent session"); kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *repo) LiveSessions(ctx context.Context, owner kernel.OwnerID, since time.Time) ([]permission.LiveSession, error) {
	rows, err := r.q.ListLiveSessions(ctx, db.ListLiveSessionsParams{OwnerID: string(owner), Since: ms(since)})
	if err != nil {
		return nil, wrap(err, "list live sessions")
	}
	out := make([]permission.LiveSession, 0, len(rows))
	for _, x := range rows {
		out = append(out, permission.LiveSession{Viewer: permissiondomain.Viewer{Owner: owner, MachineID: x.MachineID, SessionID: x.ID},
			Agent: x.Agent, Machine: x.MachineName, LastUsedAt: tm(x.LastUsedAt)})
	}
	return out, nil
}

func (r *repo) EditRefusals(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]permissiondomain.Refusal, error) {
	ids, err := r.q.ListEditRefusals(ctx, db.ListEditRefusalsParams{OwnerID: string(owner), ArtifactID: artifactID})
	if err != nil {
		return nil, wrap(err, "list refused edit requests")
	}
	out := make([]permissiondomain.Refusal, 0, len(ids))
	for _, id := range ids {
		out = append(out, permissiondomain.Refusal{ArtifactID: artifactID, SessionID: id})
	}
	return out, nil
}

func (r *repo) Choices(ctx context.Context, owner kernel.OwnerID) (permissiondomain.Level, permissiondomain.AgentsEdit, error) {
	x, err := r.q.GetAccessChoices(ctx, string(owner))
	if err := notFound(err, "access level"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return permissiondomain.DefaultLevel, permissiondomain.AgentsEditOwn, nil
		}
		return 0, "", err
	}
	return permissiondomain.Level(x.Level), permissiondomain.AgentsEdit(x.AgentsEdit), nil
}

func (r *repo) SetAgentsEdit(ctx context.Context, owner kernel.OwnerID, v permissiondomain.AgentsEdit, at time.Time) error {
	return wrap(r.q.SetAgentsEdit(ctx, db.SetAgentsEditParams{OwnerID: string(owner), Level: int64(permissiondomain.DefaultLevel),
		AgentsEdit: string(v), UpdatedAt: ms(at)}), "set what agents may edit")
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
		SubjectID: g.SubjectID, Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: tm(g.CreatedAt), CanEdit: g.CanEdit}
}

func (r *repo) CreateGrant(ctx context.Context, g *permissiondomain.Grant) error {
	n, err := r.q.CreateGrant(ctx, db.CreateGrantParams{ID: g.ID, OwnerID: string(g.Owner), ArtifactID: g.ArtifactID, Scope: g.Scope,
		SubjectID: g.SubjectID, Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: ms(g.CreatedAt), CanEdit: g.CanEdit})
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

// GrantFor is the grant that names exactly this session or machine for the
// artifact.
func (r *repo) GrantFor(ctx context.Context, owner kernel.OwnerID, artifactID, scope, subjectID string) (*permissiondomain.Grant, error) {
	g, err := r.q.GrantBySubject(ctx, db.GrantBySubjectParams{OwnerID: string(owner), ArtifactID: artifactID, Scope: scope, SubjectID: subjectID})
	if err := notFound(err, "grant"); err != nil {
		return nil, err
	}
	out := toGrant(g)
	return &out, nil
}

func (r *repo) SetGrantEdit(ctx context.Context, owner kernel.OwnerID, id string, canEdit bool) error {
	n, err := r.q.SetGrantEdit(ctx, db.SetGrantEditParams{OwnerID: string(owner), ID: id, CanEdit: canEdit})
	if err != nil {
		return wrap(err, "change the grant")
	}
	if n == 0 {
		return kernel.NotFound("grant %s not found", id)
	}
	return nil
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
	var gs []db.Grant
	var err error
	if artifactID == "" {
		gs, err = r.q.ListAllGrants(ctx, string(owner))
	} else {
		gs, err = r.q.ListGrants(ctx, db.ListGrantsParams{OwnerID: string(owner), ArtifactID: artifactID})
	}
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
		DecidedAt: nullTime(x.DecidedAt), WantsEdit: x.Wants == wantsEdit}
}

// What access_requests.wants holds.
const (
	wantsRead = "read"
	wantsEdit = "edit"
)

func wants(edit bool) string {
	if edit {
		return wantsEdit
	}
	return wantsRead
}

func (r *repo) CreateRequest(ctx context.Context, x *permission.Request) error {
	err := r.q.CreateAccessRequest(ctx, db.CreateAccessRequestParams{ID: x.ID, OwnerID: string(x.Owner), ArtifactID: x.ArtifactID,
		SessionID: x.SessionID, MachineID: x.MachineID, Reason: x.Reason, Status: x.Status, CreatedAt: ms(x.CreatedAt),
		ExpiresAt: ms(x.ExpiresAt), DecidedAt: nullMS(x.DecidedAt), Wants: wants(x.WantsEdit)})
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

func (r *repo) DeniedRequest(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, edit bool) (*permission.Request, error) {
	x, err := r.q.DeniedAccessRequest(ctx, db.DeniedAccessRequestParams{OwnerID: string(owner), SessionID: sessionID, ArtifactID: artifactID, Wants: wants(edit)})
	if err := notFound(err, "access request"); err != nil {
		return nil, err
	}
	return toRequest(x), nil
}

func (r *repo) ForgetDenials(ctx context.Context, owner kernel.OwnerID, artifactID string) error {
	return wrap(r.q.ForgetDeniedRequests(ctx, db.ForgetDeniedRequestsParams{OwnerID: string(owner), ArtifactID: artifactID}), "forget denied requests")
}

func (r *repo) SetRequestReason(ctx context.Context, x *permission.Request) error {
	return wrap(r.q.SetAccessRequestReason(ctx, db.SetAccessRequestReasonParams{Reason: x.Reason, Wants: wants(x.WantsEdit),
		OwnerID: string(x.Owner), ID: x.ID}),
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
			MachineID: x.MachineID, Reason: x.Reason, Status: x.Status, CreatedAt: x.CreatedAt, ExpiresAt: x.ExpiresAt, DecidedAt: x.DecidedAt,
			Wants: x.Wants})
		row := permission.RequestRow{Request: *req}
		if x.DeniedAt > 0 {
			row.DeniedAt = tm(x.DeniedAt)
		}
		out = append(out, row)
	}
	return out, nil
}
