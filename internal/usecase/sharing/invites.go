package sharing

import (
	"context"
	"fmt"
	"regexp"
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
	if to.stopped {
		n = 0 // it gets no invite, so none has to be left: a refusal would tell the two apart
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

// inviteMail is the invite email. It never carries the title or content, and
// it opens with the server's own words: the sender is named by handle, which
// holds no spaces, and their name follows on a line of its own.
func (s *Service) inviteMail(from sharingdomain.Profile, to, token string) *account.Mail {
	who := "Someone on " + s.server()
	if from.Handle != "" {
		who = "@" + from.Handle + " on " + s.server()
	}
	text := who + " shared something with you on Cadenza.\n"
	if name := mailName(from); name != "" {
		text += "Name on their profile: " + name + "\n"
	}
	text += fmt.Sprintf("\nSign up to see it: %s/invites/%s\n\n"+
		"The invite expires in %d days.\n\nDon't want invites? Stop all invites to this address: %s/invites/stop?token=%s\n",
		s.d.BaseURL, token, sharingdomain.InviteDays, s.d.BaseURL, token)
	return &account.Mail{To: to, Subject: who + " shared something with you", Text: text}
}

// linkLike is text a mail program may turn into a link: an address with a
// scheme or "www.", a domain, or an email address. A domain can have accents
// or unseen characters around its dot, and the full stops of Chinese and
// Japanese count as one.
var linkLike = regexp.MustCompile(`(?i)://|www\.|@|[\pL\pN][\pM\p{Cf}]*[.\x{3002}\x{FF0E}\x{FF61}]\p{Cf}*[\pL\pN]`)

// mailName is the sender's name as an email to a stranger may show it: none
// when it could become a link there.
func mailName(from sharingdomain.Profile) string {
	name := kernel.CleanName(from.Name)
	if linkLike.MatchString(name) {
		return ""
	}
	return name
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
	// The card of what they came for says which handle they get, so the
	// screen that asks for one stays away.
	seen := true
	if _, err := s.SetPeople(ctx, owner, PeopleInput{HandleSeen: &seen}); err != nil {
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
