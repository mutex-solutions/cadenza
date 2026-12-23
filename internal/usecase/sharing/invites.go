package sharing

import (
	"context"
	"fmt"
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
	return s.inviteMail(from, email, token), nil
}

// inviteMail is the invite email. It never carries the title or content.
func (s *Service) inviteMail(from sharingdomain.Profile, to, token string) *account.Mail {
	who := from.Label()
	if from.Handle != "" {
		who += " (@" + from.Handle + " on " + s.server() + ")"
	}
	text := fmt.Sprintf("%s shared something with you on Cadenza.\n\nSign up to see it: %s/invites/%s\n\n"+
		"The invite expires in %d days.\n\nDon't want invites? Stop all invites to this address: %s/invites/stop?token=%s\n",
		who, s.d.BaseURL, token, sharingdomain.InviteDays, s.d.BaseURL, token)
	return &account.Mail{To: to, Subject: who + " shared something with you", Text: text}
}

// sendMail sends an invite email after its transaction committed. A failure
// is logged: the copy and the invite stand, and the sender can send again.
func (s *Service) sendMail(ctx context.Context, m *account.Mail) {
	if m == nil || s.d.Mailer == nil {
		return
	}
	if err := s.d.Mailer.Send(ctx, *m); err != nil {
		s.log.Warn("sending an invite email failed", "error", err)
	}
}

// ClaimInvite collects what an invite brought, as a share request:
// following the link is not consent to see its content.
func (s *Service) ClaimInvite(ctx context.Context, owner kernel.OwnerID, token string) (SharedList, error) {
	now := s.d.Clock.Now()
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		inv, err := r.ShareInviteByHash(ctx, kernel.HashSecret(token))
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		if err != nil || !inv.Open(now) {
			return kernel.NotFound("this invite is no longer open").WithFix("ask the sender to send it again")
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
		return s.reach(ctx, r, rec, c, p, now)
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
