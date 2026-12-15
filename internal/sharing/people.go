package sharing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Send sends a frozen copy to a person by @handle or email (R37): here, or
// through a share host where they have an account.
func (s *Service) Send(ctx context.Context, owner kernel.OwnerID, artifactID string, in spec.SendInput) (spec.SentCopy, error) {
	snap, err := s.artifacts.Snapshot(ctx, owner, artifactID)
	if err != nil {
		return spec.SentCopy{}, err
	}
	return s.send(ctx, owner, artifactID, snap, in, "")
}

func (s *Service) send(ctx context.Context, owner kernel.OwnerID, artifactID string, snap library.Snapshot, in spec.SendInput,
	sentBy string) (spec.SentCopy, error) {
	to := strings.TrimSpace(in.To)
	if to == "" {
		return spec.SentCopy{}, kernel.Invalid("say who to send it to").WithFix("give an email or a @handle")
	}
	if in.HostID != "" {
		return s.sendRemote(ctx, owner, artifactID, snap, in, sentBy)
	}
	now := s.clock.Now()
	sent := NewSent(owner, artifactID, snap.Content.Title, spec.AudiencePerson, snap.Content.Version, in.Sync, now)
	sent.To, sent.SentBy = to, sentBy
	var mail *Mail
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		c, err := NewCopy(owner, spec.AudiencePerson, s.safe(snap.Content), s.incoming("", "", "", artifactID, snap).Origin, now)
		if err != nil {
			return err
		}
		c.SentBy = sentBy
		d, err := s.deliver(ctx, r, rec, c, to)
		if err != nil {
			return err
		}
		sent.CopyID, sent.Recipient, sent.Link, mail = c.ID, d.person, s.link(c), d.mail
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, owner, spec.EventCopyChanged, artifactID, sent.ID, now)
	})
	if err != nil {
		return spec.SentCopy{}, err
	}
	s.sendMail(ctx, mail)
	return s.sentWire(ctx, sent, "")
}

// sendRemote sends through a share host: the host applies the person's
// consent, and answers only "sent" or "invited".
func (s *Service) sendRemote(ctx context.Context, owner kernel.OwnerID, artifactID string, snap library.Snapshot, in spec.SendInput,
	sentBy string) (spec.SentCopy, error) {
	h, err := s.host(ctx, s.store, owner, in.HostID)
	if err != nil {
		return spec.SentCopy{}, err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	if err := s.pushFiles(ctx, owner, conn, snap.Files); err != nil {
		return spec.SentCopy{}, err
	}
	out, err := s.remote.Create(ctx, conn, s.incoming(spec.AudiencePerson, in.To, sentBy, artifactID, snap))
	if err != nil {
		return spec.SentCopy{}, err
	}
	sent := NewSent(owner, artifactID, snap.Content.Title, spec.AudiencePerson, snap.Content.Version, in.Sync, s.clock.Now())
	sent.HostID, sent.RemoteID, sent.Link, sent.To, sent.SentBy = h.ID, out.ID, out.Link, in.To, sentBy
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, owner, spec.EventCopyChanged, artifactID, sent.ID, sent.CreatedAt)
	})
	if err != nil {
		return spec.SentCopy{}, err
	}
	return sent.Wire(h.Name, snap.Content.Version, Seen{Invited: out.State == spec.CopyInvited}), nil
}

// delivered is where a person copy went: an account here, or an invite.
type delivered struct {
	person kernel.OwnerID
	mail   *Mail
}

// deliver stores a copy for a person (an account here, or an invite) and
// applies their consent (R60–R64). A blocked sender's copy is stored but
// never shown, so the sender can't tell (R72).
func (s *Service) deliver(ctx context.Context, r Repo, rec *recorder, c *Copy, to string) (delivered, error) {
	now := s.clock.Now()
	n, err := r.CountPersonCopiesSince(ctx, c.Owner, now.Add(-time.Hour))
	if err != nil {
		return delivered{}, err
	}
	if n >= spec.SendsPerHour {
		return delivered{}, kernel.Forbidden("you sent %d copies to people in the last hour, the most allowed", spec.SendsPerHour).
			WithFix("wait an hour and send again")
	}
	p, email, err := s.findPerson(ctx, r, to)
	if err != nil {
		return delivered{}, err
	}
	if p.Owner == c.Owner {
		return delivered{}, kernel.Invalid("that's you").WithFix("save a copy for yourself instead")
	}
	if err := r.CreateCopy(ctx, c); err != nil {
		return delivered{}, err
	}
	if p.Owner == "" {
		m, err := s.invite(ctx, r, c, email)
		return delivered{mail: m}, err
	}
	return delivered{person: p.Owner}, s.reach(ctx, r, rec, c, p, now)
}

// reach adds person p as the copy's recipient, as their consent decides.
func (s *Service) reach(ctx context.Context, r Repo, rec *recorder, c *Copy, p Profile, now time.Time) error {
	contact, err := r.IsContact(ctx, p.Owner, c.Owner)
	if err != nil {
		return err
	}
	blocked, err := r.IsBlocked(ctx, p.Owner, c.Owner)
	if err != nil {
		return err
	}
	d := Deliver(p, contact, blocked)
	if err := r.CreateRecipient(ctx, NewRecipient(c.ID, p.Owner, d, blocked, now)); err != nil {
		return err
	}
	switch d {
	case Accept:
		return rec.add(ctx, p.Owner, spec.EventCopyShared, "", c.ID, now)
	case AsRequest:
		return rec.add(ctx, p.Owner, spec.EventShareRequested, "", c.ID, now)
	}
	return nil
}

// findPerson resolves @handle or email to an account here; an email with
// no account returns the address for an invite.
func (s *Service) findPerson(ctx context.Context, r Repo, to string) (Profile, string, error) {
	if !strings.Contains(to, "@") || strings.HasPrefix(to, "@") {
		h := strings.TrimPrefix(to, "@")
		p, err := r.ProfileByHandle(ctx, strings.ToLower(h))
		if kernel.Is(err, kernel.KindNotFound) {
			return Profile{}, "", kernel.NotFound("nobody is @%s on %s", h, s.server()).WithFix("check the handle, or send to their email")
		}
		return p, "", err
	}
	email, err := NormalEmail(to)
	if err != nil {
		return Profile{}, "", err
	}
	p, err := r.ProfileByEmail(ctx, email)
	if kernel.Is(err, kernel.KindNotFound) {
		return Profile{}, email, nil
	}
	return p, "", err
}

// invite makes an invite for someone without an account (R40, R73) and
// returns the email to send after commit. An address that stopped all
// invites gets none, and the sender sees "invited" all the same.
func (s *Service) invite(ctx context.Context, r Repo, c *Copy, email string) (*Mail, error) {
	now := s.clock.Now()
	n, err := r.CountInvitesSince(ctx, c.Owner, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	if err := s.invites.Check(email, n); err != nil {
		return nil, err
	}
	stopped, err := r.InvitesStopped(ctx, email)
	if err != nil || stopped {
		return nil, err
	}
	inv, token := NewInvite(c.Owner, email, c.ID, now)
	if err := r.CreateInvite(ctx, inv); err != nil {
		return nil, err
	}
	from, err := r.GetProfile(ctx, c.Owner)
	if err != nil {
		return nil, err
	}
	return s.inviteMail(from, email, token), nil
}

// inviteMail is the invite email. It never carries the title or content.
func (s *Service) inviteMail(from Profile, to, token string) *Mail {
	who := from.Label()
	if from.Handle != "" {
		who += " (@" + from.Handle + " on " + s.server() + ")"
	}
	text := fmt.Sprintf("%s shared something with you on Cadenza.\n\nSign up to see it: %s/invites/%s\n\n"+
		"The invite expires in %d days.\n\nDon't want invites? Stop all invites to this address: %s/invites/stop?token=%s\n",
		who, s.baseURL, token, spec.InviteDays, s.baseURL, token)
	return &Mail{To: to, Subject: who + " shared something with you", Text: text}
}

// sendMail sends an invite email after its transaction committed. A failure
// is logged: the copy and the invite stand, and the sender can send again.
func (s *Service) sendMail(ctx context.Context, m *Mail) {
	if m == nil || s.mail == nil {
		return
	}
	if err := s.mail.Send(ctx, *m); err != nil {
		s.log.Warn("sending an invite email failed", "error", err)
	}
}

// seen is what the sender may learn of a person copy held here (R72).
func (s *Service) seen(ctx context.Context, sent *Sent) (Seen, error) {
	if sent.CopyID == "" || sent.Removed() {
		return Seen{}, nil
	}
	if sent.Recipient == "" {
		open, err := s.store.OpenInviteFor(ctx, sent.CopyID, s.clock.Now())
		return Seen{Invited: open}, err
	}
	rc, err := s.store.GetRecipient(ctx, sent.CopyID, sent.Recipient)
	if err != nil {
		return Seen{}, err
	}
	contact, err := s.store.IsContact(ctx, sent.Recipient, sent.Owner)
	return Seen{Opened: !rc.OpenedAt.IsZero(), Contact: contact}, err
}

// TakeBackFrom takes back everything you sent one person here (R79).
func (s *Service) TakeBackFrom(ctx context.Context, owner kernel.OwnerID, person string) error {
	sent, err := s.store.ListSentTo(ctx, owner, kernel.OwnerID(person))
	if err != nil {
		return err
	}
	for i := range sent {
		if err := s.remove(ctx, &sent[i]); err != nil {
			return err
		}
	}
	return nil
}

// ClaimInvite collects what an invite brought, as a share request (R40,
// R60): following the link is not consent to see its content.
func (s *Service) ClaimInvite(ctx context.Context, owner kernel.OwnerID, token string) (spec.SharedList, error) {
	now := s.clock.Now()
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		inv, err := r.InviteByHash(ctx, kernel.HashSecret(token))
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		if err != nil || !inv.Open(now) {
			return kernel.NotFound("this invite is no longer open").WithFix("ask the sender to send it again")
		}
		inv.ClaimedAt = &now
		if err := r.UpdateInvite(ctx, inv); err != nil {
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
		return spec.SharedList{}, err
	}
	return s.Shared(ctx, owner, "")
}

// StopInvites is the "stop all invites to this address" link (R73).
func (s *Service) StopInvites(ctx context.Context, token string) error {
	inv, err := s.store.InviteByHash(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("this link is not from a Cadenza invite").WithFix("use the link in the invite email")
	}
	if err != nil {
		return err
	}
	return s.store.StopInvites(ctx, inv.Email, s.clock.Now())
}
