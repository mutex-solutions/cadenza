package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// invite makes an invite for someone without an account and
// returns the email to send after commit. An address that stopped all
// invites gets none; the sender sees "Sent", as for anyone who declines.
func (s *Service) invite(ctx context.Context, r Repo, c *Copy, to target) (*account.Mail, error) {
	email := to.email
	now := s.d.Clock.Now()
	n, err := r.CountShareInvitesSince(ctx, c.Owner, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	if err := s.d.Invites.Check(email, n); err != nil {
		return nil, err
	}
	if to.stopped {
		return nil, nil
	}
	inv, token := sharingdomain.NewInvite(c.Owner, email, c.ID, now)
	if err := r.CreateShareInvite(ctx, inv); err != nil {
		return nil, err
	}
	from, err := r.GetProfile(ctx, c.Owner)
	if err != nil {
		return nil, err
	}
	return s.inviteMail(ctx, from, c, email, token), nil
}

// ClaimInvite collects what an invite brought, as a share request:
// following the link is not consent to see its content. An invite is for the
// account with the address it went to, once that is confirmed, so a forwarded
// email opens nothing; one from before v0.3.9 is for whoever has the link.
func (s *Service) ClaimInvite(ctx context.Context, owner kernel.OwnerID, token string) (SharedList, error) {
	now := s.d.Clock.Now()
	a, err := s.d.Accounts.Get(ctx, owner)
	if err != nil {
		return SharedList{}, err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		inv, err := r.ShareInviteByHash(ctx, kernel.HashSecret(token))
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		if err != nil || !inv.Open(now) {
			return kernel.NotFound("this invite is no longer open").WithFix("ask the sender to send it again")
		}
		if !inv.For(a.Email) {
			return kernel.Forbidden("this was sent to another address").WithReason(kernel.ReasonOtherAddress).
				WithFix("sign in to the account with the address the email came to; a new address there has to be confirmed first")
		}
		if err := r.LockOwner(ctx, inv.Sender); err != nil {
			return err
		}
		inv.ClaimedAt = &now
		if err := r.UpdateShareInvite(ctx, inv); err != nil {
			return err
		}
		c, err := r.GetCopy(ctx, inv.CopyID)
		if err != nil {
			return err
		}
		if c.Removed() || c.Owner == owner {
			return kernel.NotFound("what this invite brought was taken back")
		}
		p, err := r.GetProfile(ctx, owner)
		if err != nil {
			return err
		}
		if c.Audience == sharingdomain.AudiencePublic {
			_, err = s.showPage(ctx, r, rec, c, p, now)
			return err
		}
		_, err = s.reach(ctx, r, rec, c, p, now)
		return err
	})
	if err != nil {
		return SharedList{}, err
	}
	return s.Shared(ctx, owner, "")
}

// StopInvites is the "stop all invites to this address" link.
func (s *Service) StopInvites(ctx context.Context, token string) error {
	inv, err := s.d.Store.ShareInviteByHash(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("this link is not from a Cadenza invite").WithFix("use the link in the invite email")
	}
	if err != nil {
		return err
	}
	if err := s.d.Accounts.StopInvitesTo(ctx, inv.Email); err != nil {
		return err
	}
	return s.d.Store.CancelShareInvites(ctx, inv.Email, s.d.Clock.Now())
}
