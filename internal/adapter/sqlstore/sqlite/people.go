package sqlite

// This file is the source of postgres/people.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/sharing"
)

// ---- profiles, contacts, blocks and reports

func toProfile(p db.ShareProfile) sharing.Profile {
	return sharing.Profile{Owner: kernel.OwnerID(p.OwnerID), Handle: p.Handle, Name: p.Name, Email: p.Email, WhoCanSend: p.WhoCanSend}
}

func (r *repo) GetProfile(ctx context.Context, owner kernel.OwnerID) (sharing.Profile, error) {
	p, err := r.q.GetProfile(ctx, string(owner))
	if err := notFound(err, "profile"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return sharing.DefaultProfile(owner), nil
		}
		return sharing.Profile{}, err
	}
	return toProfile(p), nil
}

func (r *repo) SaveProfile(ctx context.Context, p sharing.Profile) error {
	err := r.q.SaveProfile(ctx, db.SaveProfileParams{OwnerID: string(p.Owner), Handle: p.Handle, Name: p.Name, Email: p.Email,
		WhoCanSend: p.WhoCanSend})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("@%s is taken on this server", p.Handle).WithFix("pick another handle")
	}
	return wrap(err, "save profile")
}

func (r *repo) ProfileByHandle(ctx context.Context, handle string) (sharing.Profile, error) {
	p, err := r.q.ProfileByHandle(ctx, handle)
	if err := notFound(err, "person"); err != nil {
		return sharing.Profile{}, err
	}
	return toProfile(p), nil
}

func (r *repo) ProfileByEmail(ctx context.Context, email string) (sharing.Profile, error) {
	p, err := r.q.ProfileByEmail(ctx, email)
	if err := notFound(err, "person"); err != nil {
		return sharing.Profile{}, err
	}
	return toProfile(p), nil
}

func (r *repo) AddContact(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error {
	return wrap(r.q.AddContact(ctx, db.AddContactParams{OwnerID: string(owner), PersonID: string(person), CreatedAt: ms(at)}), "add contact")
}

func (r *repo) RemoveContact(ctx context.Context, owner, person kernel.OwnerID) error {
	return wrap(r.q.RemoveContact(ctx, db.RemoveContactParams{OwnerID: string(owner), PersonID: string(person)}), "remove contact")
}

func (r *repo) IsContact(ctx context.Context, owner, person kernel.OwnerID) (bool, error) {
	n, err := r.q.IsContact(ctx, db.IsContactParams{OwnerID: string(owner), PersonID: string(person)})
	return n > 0, wrap(err, "read contact")
}

// listed is a contact or blocked person, with their profile when they have one.
type listed struct{ id, handle, name, email, who string }

func toProfiles(rows []listed) []sharing.Profile {
	out := make([]sharing.Profile, 0, len(rows))
	for _, x := range rows {
		out = append(out, sharing.Profile{Owner: kernel.OwnerID(x.id), Handle: x.handle, Name: x.name, Email: x.email, WhoCanSend: x.who})
	}
	return out
}

func (r *repo) ListContacts(ctx context.Context, owner kernel.OwnerID) ([]sharing.Profile, error) {
	rows, err := r.q.ListContacts(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list contacts")
	}
	ls := make([]listed, 0, len(rows))
	for _, x := range rows {
		ls = append(ls, listed{x.PersonID, x.Handle, x.Name, x.Email, x.WhoCanSend})
	}
	return toProfiles(ls), nil
}

func (r *repo) AddBlock(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error {
	return wrap(r.q.AddBlock(ctx, db.AddBlockParams{OwnerID: string(owner), PersonID: string(person), CreatedAt: ms(at)}), "block")
}

func (r *repo) RemoveBlock(ctx context.Context, owner, person kernel.OwnerID) error {
	return wrap(r.q.RemoveBlock(ctx, db.RemoveBlockParams{OwnerID: string(owner), PersonID: string(person)}), "unblock")
}

func (r *repo) IsBlocked(ctx context.Context, owner, person kernel.OwnerID) (bool, error) {
	n, err := r.q.IsBlocked(ctx, db.IsBlockedParams{OwnerID: string(owner), PersonID: string(person)})
	return n > 0, wrap(err, "read block")
}

func (r *repo) ListBlocked(ctx context.Context, owner kernel.OwnerID) ([]sharing.Profile, error) {
	rows, err := r.q.ListBlocked(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list blocked")
	}
	ls := make([]listed, 0, len(rows))
	for _, x := range rows {
		ls = append(ls, listed{x.PersonID, x.Handle, x.Name, x.Email, x.WhoCanSend})
	}
	return toProfiles(ls), nil
}

func (r *repo) CreateShareReport(ctx context.Context, rp *sharing.Report) error {
	return wrap(r.q.CreateShareReport(ctx, db.CreateShareReportParams{ID: rp.ID, ReporterID: string(rp.Reporter), PersonID: string(rp.Person),
		CopyID: rp.CopyID, Snapshot: toJSON(rp.Snapshot), CreatedAt: ms(rp.CreatedAt)}), "store report")
}

// ---- invites

func (r *repo) CreateInvite(ctx context.Context, i *sharing.Invite) error {
	return wrap(r.q.CreateInvite(ctx, db.CreateInviteParams{ID: i.ID, SenderID: string(i.Sender), Email: i.Email, CopyID: i.CopyID,
		TokenHash: i.TokenHash, CreatedAt: ms(i.CreatedAt), ExpiresAt: ms(i.ExpiresAt), ClaimedAt: nullMS(i.ClaimedAt)}), "store invite")
}

func (r *repo) InviteByHash(ctx context.Context, hash string) (*sharing.Invite, error) {
	i, err := r.q.InviteByHash(ctx, hash)
	if err := notFound(err, "invite"); err != nil {
		return nil, err
	}
	return &sharing.Invite{ID: i.ID, Sender: kernel.OwnerID(i.SenderID), Email: i.Email, CopyID: i.CopyID, TokenHash: i.TokenHash,
		CreatedAt: tm(i.CreatedAt), ExpiresAt: tm(i.ExpiresAt), ClaimedAt: nullTime(i.ClaimedAt)}, nil
}

func (r *repo) UpdateInvite(ctx context.Context, i *sharing.Invite) error {
	return wrap(r.q.UpdateInvite(ctx, db.UpdateInviteParams{ClaimedAt: nullMS(i.ClaimedAt), ID: i.ID}), "update invite")
}

func (r *repo) CountInvitesSince(ctx context.Context, sender kernel.OwnerID, since time.Time) (int, error) {
	n, err := r.q.CountInvitesSince(ctx, db.CountInvitesSinceParams{SenderID: string(sender), Since: ms(since)})
	return int(n), wrap(err, "count invites")
}

func (r *repo) OpenInviteFor(ctx context.Context, copyID string, now time.Time) (bool, error) {
	n, err := r.q.OpenInviteFor(ctx, db.OpenInviteForParams{CopyID: copyID, Now: ms(now)})
	return n > 0, wrap(err, "read invite")
}

// StopInvites records the stop and closes the open invites to the address.
func (r *repo) StopInvites(ctx context.Context, email string, at time.Time) error {
	if err := r.q.StopInvites(ctx, db.StopInvitesParams{Email: email, CreatedAt: ms(at)}); err != nil {
		return wrap(err, "stop invites")
	}
	return wrap(r.q.CancelInvites(ctx, db.CancelInvitesParams{Now: ms(at), Email: email}), "close invites")
}

func (r *repo) InvitesStopped(ctx context.Context, email string) (bool, error) {
	n, err := r.q.InvitesStopped(ctx, email)
	return n > 0, wrap(err, "read invite stop")
}

// ---- agents' publish requests

func toPublishRequest(x db.PublishRequest) sharing.PublishRequest {
	out := sharing.PublishRequest{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), SessionID: x.SessionID, MachineID: x.MachineID,
		Agent: x.Agent, ArtifactID: x.ArtifactID, Dest: x.Dest, HostID: x.HostID, To: x.ToPerson, Sync: x.Sync != 0, Status: x.Status,
		CreatedAt: tm(x.CreatedAt)}
	if x.DecidedAt > 0 {
		out.DecidedAt = tm(x.DecidedAt)
	}
	return out
}

func (r *repo) CreatePublishRequest(ctx context.Context, p *sharing.PublishRequest) error {
	return wrap(r.q.CreatePublishRequest(ctx, db.CreatePublishRequestParams{ID: p.ID, OwnerID: string(p.Owner), SessionID: p.SessionID,
		MachineID: p.MachineID, Agent: p.Agent, ArtifactID: p.ArtifactID, Dest: p.Dest, HostID: p.HostID, ToPerson: p.To,
		Sync: flag(p.Sync), Status: p.Status, CreatedAt: ms(p.CreatedAt)}), "store publish request")
}

func (r *repo) GetPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (*sharing.PublishRequest, error) {
	x, err := r.q.GetPublishRequest(ctx, db.GetPublishRequestParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "publish request"); err != nil {
		return nil, err
	}
	out := toPublishRequest(x)
	return &out, nil
}

// UpdatePublishRequest stores the answer if the request is still open.
func (r *repo) UpdatePublishRequest(ctx context.Context, p *sharing.PublishRequest) error {
	n, err := r.q.UpdatePublishRequest(ctx, db.UpdatePublishRequestParams{Status: p.Status, DecidedAt: ms(p.DecidedAt),
		OwnerID: string(p.Owner), ID: p.ID})
	if err != nil {
		return wrap(err, "answer publish request")
	}
	if n == 0 {
		return kernel.Conflict("this request was already answered")
	}
	return nil
}

func (r *repo) ListOpenPublishRequests(ctx context.Context, owner kernel.OwnerID) ([]sharing.PublishRequest, error) {
	rows, err := r.q.ListOpenPublishRequests(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list publish requests")
	}
	out := make([]sharing.PublishRequest, 0, len(rows))
	for _, x := range rows {
		out = append(out, toPublishRequest(x))
	}
	return out, nil
}
