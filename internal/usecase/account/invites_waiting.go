package account

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type inviteReader interface {
	GetInviteByToken(ctx context.Context, tokenHash string) (*Invite, error)
}

// InviteRepo is the part of a sign-in transaction needed to use the
// invitation that waits for an address.
type InviteRepo interface {
	inviteReader
	OpenInvites(ctx context.Context, now time.Time) ([]Invite, error)
	AcceptInvite(ctx context.Context, id string, by kernel.OwnerID, at time.Time) (bool, error)
}

// UseInviteTo uses the newest invitation to email whose link would still work
// for the account id, which the caller just made in r with that address
// confirmed. It returns the invitation's role, or "" when none waits.
func (s *Service) UseInviteTo(ctx context.Context, r InviteRepo, email string, id kernel.OwnerID) (string, error) {
	now := s.d.Clock.Now()
	open, err := r.OpenInvites(ctx, now) // newest first
	if err != nil {
		return "", err
	}
	email = NormalizeEmail(email)
	for i := range open {
		if email == "" || open[i].Email != email {
			continue
		}
		inv, err := s.usableInviteOf(ctx, r, open[i].TokenHash)
		if kernel.Is(err, kernel.KindNotFound) {
			continue
		}
		if err != nil {
			return "", err
		}
		// Not ok: used or cancelled, or its sender out, since it was read.
		if ok, err := r.AcceptInvite(ctx, inv.ID, id, now); err != nil {
			return "", err
		} else if ok {
			return inv.Role, nil
		}
	}
	return "", nil
}
