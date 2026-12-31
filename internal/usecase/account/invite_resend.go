package account

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// storeInvite stores inv, and first ends the invite it resends, if any.
func (s *Service) storeInvite(ctx context.Context, r Repo, inv *Invite, resends string) error {
	if resends != "" {
		if err := s.endResent(ctx, r, resends, inv); err != nil {
			return err
		}
	}
	return r.CreateInvite(ctx, inv)
}

// endResent closes the invite that inv takes the place of, which is to the same
// address with the same role. Whoever closes it first wins: the person who
// accepts it, or another admin. One that ran out can be resent too.
func (s *Service) endResent(ctx context.Context, r Repo, id string, inv *Invite) error {
	unused, err := r.OpenInvites(ctx, time.UnixMilli(0))
	if err != nil {
		return err
	}
	ok := slices.ContainsFunc(unused, func(o Invite) bool { return o.ID == id && o.Email == inv.Email && o.Role == inv.Role })
	if ok {
		ok, err = r.CloseInvite(ctx, id, inv.CreatedAt)
	}
	if err != nil {
		return err
	}
	if !ok {
		return errNoOpenInvite(id)
	}
	// Just before the new one's line, so that the log reads in this order.
	return r.AddAction(ctx, &Action{ID: kernel.NewID("al"), At: inv.CreatedAt.Add(-time.Millisecond), Actor: inv.InvitedBy, Action: "invite-revoke", Target: id})
}

// RevokeInvite cancels an invite; its link stops working.
func (s *Service) RevokeInvite(ctx context.Context, actor kernel.OwnerID, id string) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		// An admin's invite is the owner's to cancel, as an admin's account is.
		me, err := holdAdmin(ctx, r, actor)
		if err != nil {
			return err
		}
		if me.Role != RoleOwner {
			open, err := r.OpenInvites(ctx, s.d.Clock.Now())
			if err != nil {
				return err
			}
			for _, inv := range open {
				if inv.ID == id && inv.Role == RoleAdmin {
					return kernel.Forbidden("only the owner can cancel an admin's invite")
				}
			}
		}
		ok, err := r.CloseInvite(ctx, id, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return errNoOpenInvite(id)
		}
		return s.log(ctx, r, actor, "invite-revoke", id, "")
	})
}

func errNoOpenInvite(id string) error { return kernel.NotFound("no open invite %s", id) }
