package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func (r *repo) CreateInviteLink(ctx context.Context, l account.InviteLink, hash string, at time.Time) error {
	return wrap(r.q.CreateInviteLink(ctx, db.CreateInviteLinkParams{ID: l.ID, TokenHash: hash, InvitedBy: l.InvitedBy,
		CreatedAt: ms(at), ExpiresAt: l.ExpiresAt, People: l.People}), "create invite link")
}

func (r *repo) EndInviteLink(ctx context.Context, id string) error {
	n, err := r.q.EndInviteLink(ctx, id)
	return oneRow(n, err, "invite link", "end invite link")
}

func (r *repo) CheckInviteLink(ctx context.Context, hash string, now time.Time) error {
	n, err := r.q.CountOpenInviteLinks(ctx, db.CountOpenInviteLinksParams{TokenHash: hash, Now: ms(now)})
	switch {
	case err != nil:
		return wrap(err, "check invite link")
	case n.StillOpen > 0:
		return nil
	case n.UsedUp > 0:
		return account.InviteUsed(inviteLinkClosed)
	}
	return errInviteLinkClosed()
}

const inviteLinkClosed = "this invite link is no longer valid"

func errInviteLinkClosed() error {
	return kernel.NotFound(inviteLinkClosed).WithFix("ask for a new invite link")
}

// The conditional write takes the row lock before recording who joined. A
// concurrent join or revocation must see the remaining count after commit.
func (r *repo) UseInviteLink(ctx context.Context, hash string, member kernel.OwnerID, now time.Time) error {
	n, err := r.q.TakeInvitePlace(ctx, db.TakeInvitePlaceParams{TokenHash: hash, Now: ms(now)})
	if err != nil {
		return wrap(err, "take invite place")
	}
	if n == 0 {
		if err := r.CheckInviteLink(ctx, hash, now); err != nil {
			return err
		}
		return errInviteLinkClosed() // it opened again since
	}
	return wrap(r.q.RecordInviteJoin(ctx, db.RecordInviteJoinParams{MemberID: string(member), TokenHash: hash}), "record who joined")
}

func (r *repo) JoinedByLink(ctx context.Context, hash string, member kernel.OwnerID) (bool, error) {
	n, err := r.q.CountInviteJoins(ctx, db.CountInviteJoinsParams{TokenHash: hash, MemberID: string(member)})
	return n > 0, wrap(err, "read who joined")
}

func (r *repo) InviteLinks(ctx context.Context) ([]account.InviteLink, error) {
	rows, err := r.q.ListInviteLinks(ctx)
	if err != nil {
		return nil, wrap(err, "list invite links")
	}
	links := make([]account.InviteLink, 0)
	for _, row := range rows {
		if len(links) == 0 || links[len(links)-1].ID != row.ID {
			links = append(links, account.InviteLink{ID: row.ID, InvitedBy: row.InvitedBy, People: row.People, Used: row.Used,
				Ended: row.Ended != 0, ExpiresAt: row.ExpiresAt, Joined: []string{}})
		}
		if row.MemberID != "" {
			l := &links[len(links)-1]
			l.Joined = append(l.Joined, row.MemberID)
		}
	}
	return links, nil
}
