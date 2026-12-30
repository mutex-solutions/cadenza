package store

import (
	"context"
	"math"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Invites, reports and the admins' log (account.Repo).

func inviteOf(i db.Invite) account.Invite {
	return account.Invite{ID: i.ID, TokenHash: i.TokenHash, Email: i.Email, Role: i.Role, InvitedBy: kernel.OwnerID(i.InvitedBy),
		CreatedAt: tm(i.CreatedAt), ExpiresAt: tm(i.ExpiresAt), AcceptedBy: kernel.OwnerID(i.AcceptedBy), ClosedAt: nullTime(i.ClosedAt)}
}

func (r *repo) CreateInvite(ctx context.Context, i *account.Invite) error {
	return wrap(r.q.CreateInvite(ctx, db.CreateInviteParams{ID: i.ID, TokenHash: i.TokenHash, Email: i.Email, Role: i.Role,
		InvitedBy: string(i.InvitedBy), CreatedAt: ms(i.CreatedAt), ExpiresAt: ms(i.ExpiresAt)}), "create invite")
}

func (r *repo) GetInviteByToken(ctx context.Context, tokenHash string) (*account.Invite, error) {
	i, err := r.q.GetInviteByToken(ctx, tokenHash)
	if err := notFound(err, "invite"); err != nil {
		return nil, err
	}
	inv := inviteOf(i.Invite)
	inv.SenderOut = i.ByAdmin == 0
	return &inv, nil
}

func (r *repo) OpenInvites(ctx context.Context, now time.Time) ([]account.Invite, error) {
	rows, err := r.q.ListOpenInvites(ctx, ms(now))
	out := make([]account.Invite, 0, len(rows))
	for _, i := range rows {
		out = append(out, inviteOf(i))
	}
	return out, wrap(err, "list invites")
}

func (r *repo) CountInvitesSince(ctx context.Context, by kernel.OwnerID, since time.Time) (int64, error) {
	n, err := r.q.CountInvitesSince(ctx, db.CountInvitesSinceParams{InvitedBy: string(by), Since: ms(since)})
	if err != nil {
		return 0, wrap(err, "count invites")
	}
	places, err := r.q.CountInvitePlaces(ctx, db.CountInvitePlacesParams{InvitedBy: string(by), Since: ms(since)})
	return n + places, wrap(err, "count invite places")
}

func (r *repo) CloseInvite(ctx context.Context, id string, at time.Time) (bool, error) {
	n, err := r.q.CloseInvite(ctx, db.CloseInviteParams{ID: id, ClosedAt: nullMS(&at)})
	return n > 0, wrap(err, "close invite")
}

func (r *repo) AcceptInvite(ctx context.Context, id string, by kernel.OwnerID, at time.Time) (bool, error) {
	n, err := r.q.AcceptInvite(ctx, db.AcceptInviteParams{ID: id, AcceptedBy: string(by), ClosedAt: nullMS(&at)})
	return n > 0, wrap(err, "accept invite")
}

func (r *repo) CloseInvitesTo(ctx context.Context, email string, at time.Time) error {
	return wrap(r.q.CloseInvitesTo(ctx, db.CloseInvitesToParams{Email: email, ClosedAt: nullMS(&at)}), "close invites")
}

func (r *repo) InviteStopped(ctx context.Context, email string) (bool, error) {
	n, err := r.q.InviteStopped(ctx, email)
	return n > 0, wrap(err, "read invite stops")
}

func (r *repo) AddInviteStop(ctx context.Context, email string, at time.Time) error {
	return wrap(r.q.AddInviteStop(ctx, db.AddInviteStopParams{Email: email, CreatedAt: ms(at)}), "stop invites")
}

func (r *repo) RemoveInviteStop(ctx context.Context, email string) error {
	return wrap(r.q.RemoveInviteStop(ctx, email), "allow invites")
}

func (r *repo) CreateAccountReport(ctx context.Context, rp *account.Report) error {
	return wrap(r.q.CreateAccountReport(ctx, db.CreateAccountReportParams{ID: rp.ID, Kind: rp.Kind, AccountID: string(rp.AccountID),
		TargetRef: rp.TargetRef, Title: rp.Title, Reason: rp.Reason, Reporter: rp.Reporter, Snapshot: rp.Snapshot,
		CreatedAt: ms(rp.CreatedAt), ShownAt: msOrZero(rp.ShownAt), SeenVersion: int64(rp.SeenVersion), ReporterID: string(rp.ReporterID)}), "create report")
}

func (r *repo) GetAccountReport(ctx context.Context, id string) (*account.Report, error) {
	x, err := r.q.GetAccountReport(ctx, id)
	if err := notFound(err, "report"); err != nil {
		return nil, err
	}
	return &account.Report{ID: x.ID, Kind: x.Kind, AccountID: kernel.OwnerID(x.AccountID), TargetRef: x.TargetRef, Title: x.Title,
		Reason: x.Reason, Reporter: x.Reporter, Snapshot: x.Snapshot, Status: x.Status, HandledBy: kernel.OwnerID(x.HandledBy),
		Note: x.Note, CreatedAt: tm(x.CreatedAt), ClosedAt: nullTime(x.ClosedAt), ShownAt: tmOrZero(x.ShownAt), SeenVersion: int(x.SeenVersion),
		ReporterID: kernel.OwnerID(x.ReporterID)}, nil
}

func (r *repo) ListAccountReports(ctx context.Context) ([]account.Report, error) {
	rows, err := r.q.ListAccountReports(ctx)
	out := make([]account.Report, 0, len(rows))
	for _, x := range rows {
		out = append(out, account.Report{ID: x.ID, Kind: x.Kind, AccountID: kernel.OwnerID(x.AccountID), TargetRef: x.TargetRef,
			Title: x.Title, Reason: x.Reason, Reporter: x.Reporter, Status: x.Status, HandledBy: kernel.OwnerID(x.HandledBy),
			Note: x.Note, CreatedAt: tm(x.CreatedAt), ClosedAt: nullTime(x.ClosedAt)})
	}
	return out, wrap(err, "list reports")
}

func (r *repo) CountOpenAccountReports(ctx context.Context) (int64, error) {
	n, err := r.q.CountOpenAccountReports(ctx)
	return n, wrap(err, "count open reports")
}

func (r *repo) OpenAccountReportOn(ctx context.Context, by kernel.OwnerID, kind, targetRef, snapshot string) (string, error) {
	id, err := r.q.OpenAccountReportOn(ctx, db.OpenAccountReportOnParams{Kind: kind, TargetRef: targetRef, Snapshot: snapshot, ReporterID: string(by)})
	return id, notFound(err, "open report")
}

func (r *repo) AddToAccountReport(ctx context.Context, id, reason string, seen int) (bool, error) {
	n, err := r.q.AddToAccountReport(ctx, db.AddToAccountReportParams{ID: id, Reason: reason, SeenVersion: int64(seen)})
	return n > 0, wrap(err, "add to report")
}

func (r *repo) ClaimAccountReport(ctx context.Context, id string, admin kernel.OwnerID) error {
	_, err := r.q.ClaimAccountReport(ctx, db.ClaimAccountReportParams{ID: id, HandledBy: string(admin)})
	return wrap(err, "claim report")
}

func (r *repo) ReleaseAccountReports(ctx context.Context, admin kernel.OwnerID) error {
	return wrap(r.q.ReleaseAccountReports(ctx, string(admin)), "release reports")
}

func (r *repo) CloseAccountReport(ctx context.Context, id string, handler kernel.OwnerID, status, note string, at time.Time) (bool, error) {
	n, err := r.q.CloseAccountReport(ctx, db.CloseAccountReportParams{ID: id, HandledBy: string(handler), Status: status, Note: note, ClosedAt: nullMS(&at)})
	return n > 0, wrap(err, "close report")
}

func (r *repo) AddAction(ctx context.Context, a *account.Action) error {
	return wrap(r.q.AddAdminAction(ctx, db.AddAdminActionParams{ID: a.ID, At: ms(a.At), Actor: string(a.Actor), Action: a.Action,
		Target: a.Target, Detail: a.Detail}), "log admin action")
}

func (r *repo) ActedSince(ctx context.Context, actor kernel.OwnerID, action, target string, since time.Time) (bool, error) {
	n, err := r.q.CountAdminActions(ctx, db.CountAdminActionsParams{Since: ms(since), Actor: string(actor), Action: action, Target: target})
	return n > 0, wrap(err, "look in the admin log")
}

func (r *repo) ListActions(ctx context.Context, before *account.ActionCursor, limit int) ([]account.Action, error) {
	in := db.ListAdminActionsParams{BeforeAt: math.MaxInt64, RowLimit: int64(limit)}
	if before != nil {
		in.BeforeAt, in.BeforeID = before.At, before.ID
	}
	rows, err := r.q.ListAdminActions(ctx, in)
	out := make([]account.Action, 0, len(rows))
	for _, x := range rows {
		a := account.Action{ID: x.ID, At: tm(x.At), Actor: kernel.OwnerID(x.Actor), Action: x.Action,
			Target: x.Target, Detail: x.Detail, InviteEmail: x.InviteEmail}
		if x.ActorID.Valid {
			a.By = &account.Account{ID: a.Actor, Name: x.ActorName, Email: x.ActorEmail, Role: x.ActorRole}
		}
		if x.TargetID.Valid {
			a.About = &account.Account{ID: kernel.OwnerID(x.Target), Name: x.TargetName, Email: x.TargetEmail, Role: x.TargetRole}
		}
		out = append(out, a)
	}
	return out, wrap(err, "list admin log")
}
