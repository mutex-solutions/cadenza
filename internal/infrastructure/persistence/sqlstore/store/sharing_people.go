package store

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func toProfile(p db.ShareProfile) sharingdomain.Profile {
	return sharingdomain.Profile{Owner: kernel.OwnerID(p.OwnerID), Handle: p.Handle, Name: p.Name, Email: p.Email, WhoCanSend: p.WhoCanSend,
		Kept: p.Kept, KeptFrom: p.KeptFrom, Asked: p.Asked, ChangedAt: tmOrZero(p.ChangedAt), Taken: p.Taken}
}

func (r *repo) GetProfile(ctx context.Context, owner kernel.OwnerID) (sharingdomain.Profile, error) {
	p, err := r.q.GetProfile(ctx, string(owner))
	if err := notFound(err, "profile"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return sharingdomain.DefaultProfile(owner), nil
		}
		return sharingdomain.Profile{}, err
	}
	return toProfile(p), nil
}

// Profiles leaves out the emails: only their owners see those (GetProfile).
func (r *repo) Profiles(ctx context.Context, ids []kernel.OwnerID) (map[kernel.OwnerID]sharingdomain.Profile, error) {
	out := make(map[kernel.OwnerID]sharingdomain.Profile, len(ids))
	var args []any
	var marks []string
	for _, id := range ids {
		if _, ok := out[id]; ok {
			continue
		}
		out[id] = sharingdomain.DefaultProfile(id)
		args = append(args, string(id))
		marks = append(marks, arg(r.dialect, len(args)))
	}
	if len(args) == 0 {
		return out, nil
	}
	rows, err := r.read.QueryContext(ctx, `SELECT owner_id, handle, name, who_can_send, kept, kept_from, asked, changed_at, taken
FROM share_profiles WHERE owner_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, wrap(err, "read profiles")
	}
	defer rows.Close()
	for rows.Next() {
		var p db.ShareProfile
		if err := rows.Scan(&p.OwnerID, &p.Handle, &p.Name, &p.WhoCanSend, &p.Kept, &p.KeptFrom, &p.Asked, &p.ChangedAt, &p.Taken); err != nil {
			return nil, wrap(err, "read profile")
		}
		out[kernel.OwnerID(p.OwnerID)] = toProfile(p)
	}
	return out, wrap(rows.Err(), "read profiles")
}

// HandlesFor is one statement, so an agent's reads don't ask for who blocked
// viewer besides. The rule is that of the query ListBlockers.
func (r *repo) HandlesFor(ctx context.Context, viewer kernel.OwnerID, ids []kernel.OwnerID) (map[kernel.OwnerID]string, error) {
	out := make(map[kernel.OwnerID]string, len(ids))
	args := []any{string(viewer)}
	var marks []string
	for _, id := range ids {
		if _, ok := out[id]; ok {
			continue
		}
		out[id] = ""
		args = append(args, string(id))
		marks = append(marks, arg(r.dialect, len(args)))
	}
	if len(marks) == 0 {
		return out, nil
	}
	rows, err := r.read.QueryContext(ctx, `SELECT p.owner_id, COALESCE(b.handle, p.handle)
FROM share_profiles p LEFT JOIN share_blocks b ON b.owner_id = p.owner_id AND b.person_id = `+arg(r.dialect, 1)+`
WHERE p.owner_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, wrap(err, "read handles")
	}
	defer rows.Close()
	for rows.Next() {
		var id, handle string
		if err := rows.Scan(&id, &handle); err != nil {
			return nil, wrap(err, "read handle")
		}
		out[kernel.OwnerID(id)] = handle
	}
	return out, wrap(rows.Err(), "read handles")
}

func (r *repo) SaveProfile(ctx context.Context, p sharingdomain.Profile) error {
	err := r.q.SaveProfile(ctx, db.SaveProfileParams{OwnerID: string(p.Owner), Handle: p.Handle, Name: p.Name, Email: p.Email,
		WhoCanSend: p.WhoCanSend, Kept: p.Kept, KeptFrom: p.KeptFrom, HandleKey: sharingdomain.Skeleton(cmp.Or(p.Handle, p.Kept)),
		Asked: p.Asked, ChangedAt: msOrZero(p.ChangedAt), Taken: p.Taken, SearchWords: sqlstore.PeopleWords(p.Handle, p.Name)})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("@%s is taken on this server", p.Handle).WithFix("pick another handle")
	}
	if err == nil {
		err = r.q.RecordMentionName(ctx, db.RecordMentionNameParams{OwnerID: string(p.Owner), HandleText: p.Handle})
	}
	return wrap(err, "save profile")
}

func (r *repo) ProfileByHandle(ctx context.Context, handle string) (sharingdomain.Profile, error) {
	p, err := r.q.ProfileByHandle(ctx, handle)
	if err := notFound(err, "person"); err != nil {
		return sharingdomain.Profile{}, err
	}
	return toProfile(p), nil
}

func (r *repo) AddContact(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error {
	return wrap(r.q.AddContact(ctx, db.AddContactParams{OwnerID: string(owner), PersonID: string(person), CreatedAt: ms(at)}), "add contact")
}

func (r *repo) RemoveContact(ctx context.Context, owner, person kernel.OwnerID) error {
	return wrap(r.q.RemoveContact(ctx, db.RemoveContactParams{OwnerID: string(owner), PersonID: string(person)}), "remove contact")
}

func (r *repo) Standing(ctx context.Context, owner, person kernel.OwnerID) (sharing.Standing, error) {
	n, err := r.q.Standing(ctx, db.StandingParams{OwnerID: string(owner), PersonID: string(person)})
	return sharing.Standing{Contact: n.Contact > 0, Blocked: n.Blocked > 0, BlockedBy: n.BlockedBy > 0}, wrap(err, "read contact")
}

// listed is a contact or blocked person, with what others see of their profile
// when they have one.
type listed struct{ id, handle, name, who string }

func toProfiles(rows []listed) []sharingdomain.Profile {
	out := make([]sharingdomain.Profile, 0, len(rows))
	for _, x := range rows {
		out = append(out, sharingdomain.Profile{Owner: kernel.OwnerID(x.id), Handle: x.handle, Name: x.name, WhoCanSend: x.who})
	}
	return out
}

func (r *repo) ListContacts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Profile, error) {
	rows, err := r.q.ListContacts(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list contacts")
	}
	ls := make([]listed, 0, len(rows))
	for _, x := range rows {
		ls = append(ls, listed{x.PersonID, x.Handle, x.Name, x.WhoCanSend})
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

func (r *repo) ListBlocked(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Profile, error) {
	rows, err := r.q.ListBlocked(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list blocked")
	}
	ls := make([]listed, 0, len(rows))
	for _, x := range rows {
		ls = append(ls, listed{x.PersonID, x.Handle, x.Name, x.WhoCanSend})
	}
	return toProfiles(ls), nil
}

func (r *repo) CreateShareInvite(ctx context.Context, i *sharingdomain.Invite) error {
	return wrap(r.q.CreateShareInvite(ctx, db.CreateShareInviteParams{ID: i.ID, SenderID: string(i.Sender), Email: i.Email, CopyID: i.CopyID,
		TokenHash: i.TokenHash, CreatedAt: ms(i.CreatedAt), ExpiresAt: ms(i.ExpiresAt), ClaimedAt: nullMS(i.ClaimedAt), EmailOnly: flag(i.EmailOnly)}), "store invite")
}

func (r *repo) ShareInviteByHash(ctx context.Context, hash string) (*sharingdomain.Invite, error) {
	i, err := r.q.ShareInviteByHash(ctx, hash)
	if err := notFound(err, "invite"); err != nil {
		return nil, err
	}
	return shareInvite(&i), nil
}

func shareInvite(i *db.ShareInvite) *sharingdomain.Invite {
	return &sharingdomain.Invite{ID: i.ID, Sender: kernel.OwnerID(i.SenderID), SenderName: i.SenderName, Email: i.Email, CopyID: i.CopyID, TokenHash: i.TokenHash,
		CreatedAt: tm(i.CreatedAt), ExpiresAt: tm(i.ExpiresAt), ClaimedAt: nullTime(i.ClaimedAt), EmailOnly: i.EmailOnly != 0}
}

func (r *repo) ListOpenShareInvitesTo(ctx context.Context, email string, now time.Time) ([]*sharingdomain.Invite, error) {
	rows, err := r.q.ListOpenShareInvitesTo(ctx, db.ListOpenShareInvitesToParams{Email: email, Now: ms(now)})
	if err != nil {
		return nil, wrap(err, "list invites to an address")
	}
	out := make([]*sharingdomain.Invite, len(rows))
	for i := range rows {
		out[i] = shareInvite(&rows[i])
	}
	return out, nil
}

func (r *repo) UpdateShareInvite(ctx context.Context, i *sharingdomain.Invite) error {
	n, err := r.q.UpdateShareInvite(ctx, db.UpdateShareInviteParams{ClaimedAt: nullMS(i.ClaimedAt), ID: i.ID})
	if err != nil {
		return wrap(err, "update invite")
	}
	if n == 0 {
		return kernel.NotFound("this invite is no longer open").WithFix("ask the sender to send it again")
	}
	return nil
}

func (r *repo) CountShareInvitesSince(ctx context.Context, sender kernel.OwnerID, since time.Time) (int, error) {
	n, err := r.q.CountShareInvitesSince(ctx, db.CountShareInvitesSinceParams{SenderID: string(sender), Since: ms(since)})
	return int(n), wrap(err, "count invites")
}

func (r *repo) OpenShareInviteTo(ctx context.Context, email string, now time.Time) (bool, error) {
	n, err := r.q.OpenShareInviteTo(ctx, db.OpenShareInviteToParams{Email: email, Now: ms(now)})
	return n > 0, wrap(err, "read invite")
}

func (r *repo) OpenCopyInviteTo(ctx context.Context, copyID, email string, now time.Time) (bool, error) {
	n, err := r.q.OpenCopyInviteTo(ctx, db.OpenCopyInviteToParams{CopyID: copyID, Email: email, Now: ms(now)})
	return n > 0, wrap(err, "read invite")
}

func (r *repo) AskedCopyInvite(ctx context.Context, copyID, email string, after time.Time) (bool, error) {
	n, err := r.q.AskedCopyInvite(ctx, db.AskedCopyInviteParams{CopyID: copyID, Email: email, After: ms(after)})
	return n > 0, wrap(err, "find whom a page was given to")
}

// CancelShareInvites closes the open invites to an address that stopped them.
func (r *repo) CancelShareInvites(ctx context.Context, email string, at time.Time) error {
	return wrap(r.q.CancelShareInvites(ctx, db.CancelShareInvitesParams{Now: ms(at), Email: email}), "close invites")
}

func toPublishRequest(x db.PublishRequest) sharingdomain.PublishRequest {
	out := sharingdomain.PublishRequest{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), SessionID: x.SessionID, MachineID: x.MachineID,
		Agent: x.Agent, ArtifactID: x.ArtifactID, Dest: x.Dest, HostID: x.HostID, To: x.ToPerson, Sync: x.Sync != 0, Status: x.Status,
		Reason: x.Reason, Version: int(x.Version), CreatedAt: tm(x.CreatedAt)}
	if x.DecidedAt > 0 {
		out.DecidedAt = tm(x.DecidedAt)
	}
	return out
}

func (r *repo) CreatePublishRequest(ctx context.Context, p *sharingdomain.PublishRequest) error {
	var decided int64
	if !p.DecidedAt.IsZero() {
		decided = ms(p.DecidedAt)
	}
	return wrap(r.q.CreatePublishRequest(ctx, db.CreatePublishRequestParams{ID: p.ID, OwnerID: string(p.Owner), SessionID: p.SessionID,
		MachineID: p.MachineID, Agent: p.Agent, ArtifactID: p.ArtifactID, Dest: p.Dest, HostID: p.HostID, ToPerson: p.To,
		Sync: flag(p.Sync), Status: p.Status, CreatedAt: ms(p.CreatedAt), DecidedAt: decided, Reason: p.Reason, Version: int64(p.Version)}), "store publish request")
}

func (r *repo) GetPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.PublishRequest, error) {
	x, err := r.q.GetPublishRequest(ctx, db.GetPublishRequestParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "publish request"); err != nil {
		return nil, err
	}
	out := toPublishRequest(x)
	return &out, nil
}

// UpdatePublishRequest stores the answer if the request is still open.
func (r *repo) UpdatePublishRequest(ctx context.Context, p *sharingdomain.PublishRequest) error {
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

// ClaimPublishRequest moves an open request to publishing version; false if it was
// answered or claimed first.
func (r *repo) ClaimPublishRequest(ctx context.Context, owner kernel.OwnerID, id string, at time.Time, version int) (bool, error) {
	n, err := r.q.ClaimPublishRequest(ctx, db.ClaimPublishRequestParams{DecidedAt: ms(at), Version: int64(version), OwnerID: string(owner), ID: id})
	if err != nil {
		return false, wrap(err, "claim publish request")
	}
	return n > 0, nil
}

// FinishPublishRequest stores the answer of a claimed request.
func (r *repo) FinishPublishRequest(ctx context.Context, p *sharingdomain.PublishRequest) error {
	n, err := r.q.FinishPublishRequest(ctx, db.FinishPublishRequestParams{Status: p.Status, DecidedAt: ms(p.DecidedAt),
		Version: int64(p.Version), OwnerID: string(p.Owner), ID: p.ID})
	if err != nil {
		return wrap(err, "finish publish request")
	}
	if n == 0 {
		return kernel.Conflict("this request was already answered")
	}
	return nil
}

// ReleasePublishRequest returns a claimed request to open for a retry.
func (r *repo) ReleasePublishRequest(ctx context.Context, owner kernel.OwnerID, id string) error {
	_, err := r.q.ReleasePublishRequest(ctx, db.ReleasePublishRequestParams{OwnerID: string(owner), ID: id})
	return wrap(err, "release publish request")
}

// ReopenPublishRequest takes back a no; false if the request is not denied
// any more or the machine that asked was removed.
func (r *repo) ReopenPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	n, err := r.q.ReopenPublishRequest(ctx, db.ReopenPublishRequestParams{OwnerID: string(owner), ID: id})
	return n > 0, wrap(err, "reopen publish request")
}

// SetPublishRequestReason changes an open request's reason; false if it was
// answered first.
func (r *repo) SetPublishRequestReason(ctx context.Context, owner kernel.OwnerID, id, reason string) (bool, error) {
	n, err := r.q.SetPublishRequestReason(ctx, db.SetPublishRequestReasonParams{Reason: reason, OwnerID: string(owner), ID: id})
	return n > 0, wrap(err, "set publish request reason")
}

// ExpirePublishRequest closes an open request unanswered; false if it was
// answered meanwhile.
func (r *repo) ExpirePublishRequest(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error) {
	n, err := r.q.ExpirePublishRequest(ctx, db.ExpirePublishRequestParams{DecidedAt: ms(at), OwnerID: string(owner), ID: id})
	return n > 0, wrap(err, "close publish request")
}

func (r *repo) ListOpenPublishRequests(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.PublishRequest, error) {
	rows, err := r.q.ListOpenPublishRequests(ctx, string(owner))
	return toPublishRequests(rows), wrap(err, "list publish requests")
}

func (r *repo) ListArtifactPublishRequests(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.PublishRequest, error) {
	rows, err := r.q.ListArtifactPublishRequests(ctx, db.ListArtifactPublishRequestsParams{OwnerID: string(owner), ArtifactID: artifactID})
	return toPublishRequests(rows), wrap(err, "list publish requests")
}

func (r *repo) ListRefusedOnHost(ctx context.Context, owner kernel.OwnerID, hostID string) ([]sharingdomain.PublishRequest, error) {
	rows, err := r.q.ListRefusedOnHost(ctx, db.ListRefusedOnHostParams{OwnerID: string(owner), HostID: hostID})
	return toPublishRequests(rows), wrap(err, "list refused publish requests")
}

func toPublishRequests(rows []db.PublishRequest) []sharingdomain.PublishRequest {
	out := make([]sharingdomain.PublishRequest, 0, len(rows))
	for _, x := range rows {
		out = append(out, toPublishRequest(x))
	}
	return out
}
