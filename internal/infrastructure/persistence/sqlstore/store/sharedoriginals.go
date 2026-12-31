package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (r *repo) SharedReach(ctx context.Context, person kernel.OwnerID, id string) (kernel.OwnerID, string, error) {
	row, err := r.q.ReachShared(ctx, db.ReachSharedParams{ArtifactID: id, PersonID: string(person), State: librarydomain.ShareIn})
	if err := notFound(err, "artifact"); err != nil {
		return "", "", err
	}
	return kernel.OwnerID(row.OwnerID), row.Role, nil
}

func (r *repo) EndSharing(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	if err := r.q.PurgeMentionAsks(ctx, db.PurgeMentionAsksParams{OwnerID: string(owner), ArtifactID: id}); err != nil {
		return wrap(err, "cancel queued mentions")
	}
	if err := r.q.CloseMentionQuestions(ctx, db.CloseMentionQuestionsParams{OwnerID: string(owner), ArtifactID: id}); err != nil {
		return wrap(err, "close mention questions")
	}
	if err := r.q.RemoveSharePeople(ctx, db.RemoveSharePeopleParams{OwnerID: string(owner), ArtifactID: id}); err != nil {
		return wrap(err, "remove the artifact's people")
	}
	return wrap(r.q.DeleteShareLinks(ctx, db.DeleteShareLinksParams{OwnerID: string(owner), ArtifactID: id, DeletedAt: ms(at)}), "delete the artifact's links")
}

func (r *repo) MemberMarks(ctx context.Context, x library.Reach) (library.Marks, error) {
	m, err := r.q.GetMemberMarks(ctx, db.GetMemberMarksParams{OwnerID: string(x.Owner()), ArtifactID: x.ArtifactID(), PersonID: string(x.Caller())})
	err = notFound(err, "marks")
	if kernel.Is(err, kernel.KindNotFound) {
		return library.Marks{}, nil
	}
	return library.Marks{ReadAt: tmOrZero(m.ReadAt), StarredAt: tmOrZero(m.StarredAt)}, err
}

func (r *repo) MarkMemberRead(ctx context.Context, x library.Reach, at time.Time) error {
	return wrap(r.q.MarkMemberRead(ctx, db.MarkMemberReadParams{OwnerID: string(x.Owner()), ArtifactID: x.ArtifactID(),
		PersonID: string(x.Caller()), ReadAt: ms(at)}), "mark read")
}

func (r *repo) StarForMember(ctx context.Context, x library.Reach, at time.Time) error {
	return wrap(r.q.StarForMember(ctx, db.StarForMemberParams{OwnerID: string(x.Owner()), ArtifactID: x.ArtifactID(),
		PersonID: string(x.Caller()), StarredAt: msOrZero(at)}), "star")
}

func (r *repo) ShownFiles(ctx context.Context, owner kernel.OwnerID, id string) ([]string, error) {
	return sqlstore.ArtifactFiles(ctx, r.read, r.dialect, owner, id)
}

func (r *repo) AddMemberUse(ctx context.Context, x library.Reach, at time.Time, add library.MemberUse) (day, minute library.MemberUse, err error) {
	today, now := at.UTC().Format("2006-01-02"), at.UTC().Format("2006-01-02T15:04")
	err = r.q.ForgetMemberUsage(ctx, db.ForgetMemberUsageParams{OwnerID: string(x.Owner()), PersonID: string(x.Caller()), Day: today, Minute: now})
	if err != nil {
		return day, minute, wrap(err, "forget what a person added before")
	}
	if add.Comments != 0 {
		// A separate minute bucket sorts after this minute and before the next,
		// so ForgetMemberUsage retires it alongside the version count.
		row, err := r.q.AddMemberUsage(ctx, db.AddMemberUsageParams{OwnerID: string(x.Owner()), PersonID: string(x.Caller()),
			Day: now + ":comments", Versions: add.Comments})
		r.returned(err, 1)
		minute.Comments = row.Versions
		return day, minute, wrap(r.ended(err), "count comments")
	}
	for in, sum := range map[string]*library.MemberUse{today: &day, now: &minute} {
		row, err := r.q.AddMemberUsage(ctx, db.AddMemberUsageParams{OwnerID: string(x.Owner()), PersonID: string(x.Caller()), Day: in,
			Bytes: add.Bytes, Versions: add.Versions})
		r.returned(err, 1)
		if err := r.ended(err); err != nil {
			return day, minute, wrap(err, "count what a person added")
		}
		*sum = library.MemberUse{Bytes: row.Bytes, Versions: row.Versions}
	}
	return day, minute, nil
}

func (r *repo) AddTrace(ctx context.Context, l library.TraceLine) error {
	if l.Action == librarydomain.TraceOpened && l.By.Kind == librarydomain.ActorAgent {
		opened, err := r.q.HasOpened(ctx, db.HasOpenedParams{OwnerID: string(l.Owner), ArtifactID: l.ArtifactID, ActorID: l.By.ID, Version: int64(l.Version)})
		if err != nil || opened != 0 {
			return wrap(err, "check whether the agent opened this version")
		}
	}
	return wrap(r.q.AddTrace(ctx, db.AddTraceParams{OwnerID: string(l.Owner), ArtifactID: l.ArtifactID, ActorKind: l.By.Kind,
		ActorID: l.By.ID, ForPerson: string(l.By.ForPerson), Action: l.Action, SubjectKind: l.SubjectKind, SubjectID: l.SubjectID,
		LinkID: l.LinkID, Version: int64(l.Version), QuestionNo: int64(l.QuestionNo), RoleFrom: l.RoleFrom, RoleTo: l.RoleTo, At: ms(l.At)}), "write the trace")
}

func (r *repo) ListTrace(ctx context.Context, owner kernel.OwnerID, id string, before int64, limit int) ([]library.TraceLine, error) {
	return r.listTrace(ctx, owner, id, before, limit, "")
}

func (r *repo) ListAgentTrace(ctx context.Context, owner kernel.OwnerID, id string, before int64, limit int) ([]library.TraceLine, error) {
	return r.listTrace(ctx, owner, id, before, limit, librarydomain.TraceMentionDropped)
}

func (r *repo) listTrace(ctx context.Context, owner kernel.OwnerID, id string, before int64, limit int, omit string) ([]library.TraceLine, error) {
	rows, err := r.q.ListTrace(ctx, db.ListTraceParams{OmitAction: omit, OwnerID: string(owner), ArtifactID: id, Before: before, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "read the trace")
	}
	out := make([]library.TraceLine, 0, len(rows))
	for _, x := range rows {
		t := x.Trace
		out = append(out, library.TraceLine{Seq: t.Seq, Owner: owner, ArtifactID: t.ArtifactID,
			By:     library.TraceActor{Kind: t.ActorKind, ID: t.ActorID, ForPerson: kernel.OwnerID(t.ForPerson)},
			Action: t.Action, SubjectKind: t.SubjectKind, SubjectID: t.SubjectID, LinkID: t.LinkID, Version: int(t.Version),
			QuestionNo: int(t.QuestionNo), RoleFrom: t.RoleFrom, RoleTo: t.RoleTo, At: tm(t.At), Agent: x.Agent})
	}
	return out, nil
}

func (r *repo) SaveSharePerson(ctx context.Context, p sharing.SharePerson) error {
	return wrap(r.q.SaveSharePerson(ctx, db.SaveSharePersonParams{OwnerID: string(p.Owner), ArtifactID: p.ArtifactID, PersonID: string(p.Person),
		Role: p.Role, State: p.State, CameBy: p.CameBy, SentToSealed: p.SentToSealed, EndsAt: msOrZero(p.EndsAt), CreatedAt: ms(p.CreatedAt),
		AcceptedAt: msOrZero(p.AcceptedAt)}), "save who may open the artifact")
}

func (r *repo) ListSharePeople(ctx context.Context, owner kernel.OwnerID, id string) ([]sharing.SharePerson, error) {
	rows, err := r.q.ListSharePeople(ctx, db.ListSharePeopleParams{OwnerID: string(owner), ArtifactID: id})
	if err != nil {
		return nil, wrap(err, "list who may open the artifact")
	}
	out := make([]sharing.SharePerson, 0, len(rows))
	for _, row := range rows {
		p := sharePerson(row.SharePerson)
		p.Closed = row.Closed != 0
		out = append(out, p)
	}
	return out, nil
}

func (r *repo) OthersCanEdit(ctx context.Context, owner kernel.OwnerID, id string, now time.Time) (bool, error) {
	n, err := r.q.CountEditors(ctx, db.CountEditorsParams{OwnerID: string(owner), ArtifactID: id, Now: ms(now)})
	return n > 0, wrap(err, "look for people who can edit the artifact")
}

func (r *repo) ListSharedWith(ctx context.Context, owner, person kernel.OwnerID) ([]sharing.SharePerson, error) {
	rows, err := r.q.ListSharedWith(ctx, db.ListSharedWithParams{OwnerID: string(owner), PersonID: string(person)})
	if err != nil {
		return nil, wrap(err, "list what a person may open")
	}
	out := make([]sharing.SharePerson, 0, len(rows))
	for _, p := range rows {
		out = append(out, sharePerson(p))
	}
	return out, nil
}

func sharePerson(p db.SharePerson) sharing.SharePerson {
	return sharing.SharePerson{AgentsOff: p.AgentsOff != 0, Owner: kernel.OwnerID(p.OwnerID), ArtifactID: p.ArtifactID, Person: kernel.OwnerID(p.PersonID), Role: p.Role,
		State: p.State, CameBy: p.CameBy, LinkID: p.LinkID, SentToSealed: p.SentToSealed, EndsAt: tmOrZero(p.EndsAt), OwnerSet: p.OwnerSet != 0, CreatedAt: tm(p.CreatedAt),
		AcceptedAt: tmOrZero(p.AcceptedAt)}
}

func (r *repo) SetShareState(ctx context.Context, p sharing.SharePerson, state string) error {
	return wrap(r.q.SetShareState(ctx, db.SetShareStateParams{OwnerID: string(p.Owner), ArtifactID: p.ArtifactID, PersonID: string(p.Person),
		State: state}), "save where a person stands")
}

func (r *repo) AcceptShareInvite(ctx context.Context, owner kernel.OwnerID, id string, person kernel.OwnerID, at time.Time) (bool, error) {
	n, err := r.q.AcceptShareInvite(ctx, db.AcceptShareInviteParams{OwnerID: string(owner), ArtifactID: id, PersonID: string(person), At: ms(at)})
	return n > 0, wrap(err, "accept an artifact")
}

func (r *repo) TakeDownArtifact(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error) {
	n, err := r.q.TakeDownArtifact(ctx, db.TakeDownArtifactParams{OwnerID: string(owner), ArtifactID: id, At: ms(at)})
	return n > 0, wrap(err, "take the artifact down")
}

func (r *repo) CloseHeldPages(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) ([]string, error) {
	ids, err := r.q.CloseHeldPages(ctx, db.CloseHeldPagesParams{RemovedAt: ms(at), OwnerID: string(owner), ArtifactID: id})
	r.returned(err, len(ids))
	return ids, wrap(r.ended(err), "close the pages of an artifact")
}

func (r *repo) ArtifactDown(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	down, err := r.q.ArtifactDown(ctx, db.ArtifactDownParams{OwnerID: string(owner), ArtifactID: id})
	return down != 0, notFound(err, "artifact")
}

func (r *repo) ListSharedByOwner(ctx context.Context, owner kernel.OwnerID) ([]sharing.SharePerson, error) {
	rows, err := r.q.ListSharedByOwner(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list who may open the owner's artifacts")
	}
	out := make([]sharing.SharePerson, 0, len(rows))
	for _, p := range rows {
		out = append(out, sharePerson(p))
	}
	return out, nil
}

// purgeSharing removes what is left of a purged artifact's sharing.
func (r *repo) purgeSharing(ctx context.Context, owner, id string) error {
	for _, purge := range []func() error{
		func() error {
			return r.q.PurgeMentionAsks(ctx, db.PurgeMentionAsksParams{OwnerID: owner, ArtifactID: id})
		},
		func() error { return r.q.PurgeMentions(ctx, db.PurgeMentionsParams{OwnerID: owner, ArtifactID: id}) },
		func() error {
			return r.q.PurgeSharePeople(ctx, db.PurgeSharePeopleParams{OwnerID: owner, ArtifactID: id})
		},
		func() error {
			return r.q.PurgeShareLinks(ctx, db.PurgeShareLinksParams{OwnerID: owner, ArtifactID: id})
		},
		func() error {
			return r.q.PurgeArtifactTakedown(ctx, db.PurgeArtifactTakedownParams{OwnerID: owner, ArtifactID: id})
		},
		func() error {
			return r.q.PurgeMemberMarks(ctx, db.PurgeMemberMarksParams{OwnerID: owner, ArtifactID: id})
		},
		func() error { return r.q.PurgeTrace(ctx, db.PurgeTraceParams{OwnerID: owner, ArtifactID: id}) },
	} {
		if err := purge(); err != nil {
			return err
		}
	}
	return nil
}

func (r *repo) AgentOriginals(ctx context.Context, person kernel.OwnerID, id string, limit int) ([]library.AgentOriginal, error) {
	query, args := sqlstore.AgentOriginalsSQL(r.dialect, string(person), id, limit)
	return r.agentOriginals(ctx, query, args)
}

func (r *repo) AgentOriginalOrOwn(ctx context.Context, person kernel.OwnerID, sessionID, id string) ([]library.AgentOriginal, error) {
	query, args := sqlstore.AgentOriginalOrOwnSQL(r.dialect, string(person), sessionID, id)
	return r.agentOriginals(ctx, query, args)
}

func (r *repo) agentOriginals(ctx context.Context, query string, args []any) ([]library.AgentOriginal, error) {
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list shared artifacts for an agent")
	}
	defer rows.Close()
	var out []library.AgentOriginal
	for rows.Next() {
		var o library.AgentOriginal
		var updated int64
		if err := rows.Scan(&o.ID, &o.Owner, &o.Role, &o.Handle, &o.Title, &o.Kind, &o.Author, &updated, &o.LatestVersion, &o.Status); err != nil {
			return nil, wrap(err, "read a shared artifact for an agent")
		}
		o.UpdatedAt = tm(updated)
		out = append(out, o)
	}
	return out, wrap(rows.Err(), "list shared artifacts for an agent")
}

func (r *repo) SetMemberAgents(ctx context.Context, x library.Reach, on bool) error {
	return wrap(r.q.SetMemberAgents(ctx, db.SetMemberAgentsParams{OwnerID: string(x.Owner()), ArtifactID: x.ArtifactID(), PersonID: string(x.Caller()), AgentsOff: flag(!on)}), "change access for your agents")
}

// LockRequestArtifact resolves an owned artifact first. For a member the
// lock belongs to the original, but the policy belongs to the member.
func (r *repo) LockRequestArtifact(ctx context.Context, person kernel.OwnerID, id string) (permissiondomain.Artifact, error) {
	t, err := r.GetThreadForUpdate(ctx, person, id)
	if err == nil {
		return t.Artifact(), nil
	}
	if !kernel.Is(err, kernel.KindNotFound) {
		return permissiondomain.Artifact{}, err
	}
	owner, _, err := r.SharedReach(ctx, person, id)
	if err != nil {
		return permissiondomain.Artifact{}, err
	}
	if _, err := r.GetThreadForUpdate(ctx, owner, id); err != nil {
		return permissiondomain.Artifact{}, err
	}
	rows, err := r.AgentOriginals(ctx, person, id, 1)
	if err != nil {
		return permissiondomain.Artifact{}, err
	}
	if len(rows) == 0 || rows[0].Owner != owner {
		return permissiondomain.Artifact{}, kernel.NotFound("artifact not found")
	}
	return rows[0].ReadAs(person), nil
}

func (r *repo) ExpireMemberRequests(ctx context.Context, owner kernel.OwnerID, id string, person kernel.OwnerID) ([]library.MemberRequest, error) {
	rows, err := r.q.ExpireMemberRequests(ctx, db.ExpireMemberRequestsParams{OriginalOwner: string(owner), ArtifactID: id, PersonID: string(person)})
	r.returned(err, len(rows))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "close member access requests")
	}
	out := make([]library.MemberRequest, len(rows))
	for i, row := range rows {
		out[i] = library.MemberRequest{Person: kernel.OwnerID(row.OwnerID), SessionID: row.SessionID, ID: row.ID}
	}
	return out, nil
}
