package sharing

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// sending is one send to a person, with an optional stable sent-copy id for
// an owner-approved request that may be retried.
type sending struct {
	owner      kernel.OwnerID
	artifactID string
	snap       library.Snapshot
	in         SendInput
	sentBy     string
	sentID     string
}

// Send sends a frozen copy to a person by @handle or email (R37): here, or
// through a share host where they have an account.
func (s *Service) Send(ctx context.Context, owner kernel.OwnerID, artifactID string, in SendInput) (SentCopy, error) {
	snap, err := s.d.Artifacts.Snapshot(ctx, owner, artifactID, in.Version)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.checkSyncVersion(ctx, owner, artifactID, in.Version, in.Sync); err != nil {
		return SentCopy{}, err
	}
	return s.send(ctx, sending{owner: owner, artifactID: artifactID, snap: snap, in: in})
}

func (s *Service) send(ctx context.Context, m sending) (SentCopy, error) {
	to := strings.TrimSpace(m.in.To)
	if to == "" {
		return SentCopy{}, kernel.Invalid("say who to send it to").WithFix("give an email or a @handle")
	}
	if m.in.HostID != "" {
		return s.sendRemote(ctx, m)
	}
	if err := s.senderNamed(ctx, m.owner); err != nil {
		return SentCopy{}, err
	}
	target, err := s.findPerson(ctx, to)
	if err != nil {
		return SentCopy{}, err
	}
	now := s.d.Clock.Now()
	sent := sharingdomain.NewSent(original(m.owner, m.artifactID, m.snap), sharingdomain.AudiencePerson, m.in.Sync, now)
	if m.sentID != "" {
		sent.ID = m.sentID
	}
	sent.To, sent.SentBy = to, m.sentBy
	var mail *account.Mail
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		c, err := NewCopy(m.owner, sharingdomain.AudiencePerson, s.safe(contentOf(m.snap)), s.incoming("", "", "", m.artifactID, m.snap).Origin, now)
		if err != nil {
			return err
		}
		c.SentBy = m.sentBy
		d, err := s.deliver(ctx, r, rec, c, target)
		if err != nil {
			return err
		}
		sent.CopyID, sent.Recipient, sent.Link, mail = c.ID, d.person, s.link(ctx, c), d.mail
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, m.owner, sharingdomain.EventCopyChanged, m.artifactID, sent.ID, now)
	})
	if err != nil {
		return SentCopy{}, err
	}
	s.sendMail(ctx, mail)
	return s.sentWire(ctx, sent, "")
}

// senderNamed refuses a send from an account with no handle: a share
// request and an invite say who sent them by handle (R60, R74), and
// without one the person can't tell who it is from.
func (s *Service) senderNamed(ctx context.Context, owner kernel.OwnerID) error {
	p, err := s.d.Store.GetProfile(ctx, owner)
	if err != nil {
		return err
	}
	if p.Handle == "" {
		return kernel.Invalid("choose your handle before you send to people: it shows them who it's from").
			WithFix("set Your handle in Settings → People, then send again")
	}
	return nil
}

// sendRemote sends through a share host: the host applies the person's
// consent, and answers only "sent" or "invited".
func (s *Service) sendRemote(ctx context.Context, m sending) (SentCopy, error) {
	h, err := s.host(ctx, s.d.Store, m.owner, m.in.HostID)
	if err != nil {
		return SentCopy{}, err
	}
	latest, err := s.latestVersion(ctx, m.owner, m.artifactID, m.snap.Version)
	if err != nil {
		return SentCopy{}, err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	if err := s.pushFiles(ctx, m.owner, conn, m.snap.Files); err != nil {
		return SentCopy{}, err
	}
	out, err := s.remote(conn).Create(ctx, conn, s.incoming(sharingdomain.AudiencePerson, m.in.To, m.sentBy, m.artifactID, m.snap))
	if err != nil {
		return SentCopy{}, err
	}
	sent := sharingdomain.NewSent(original(m.owner, m.artifactID, m.snap), sharingdomain.AudiencePerson, m.in.Sync, s.d.Clock.Now())
	if m.sentID != "" {
		sent.ID = m.sentID
	}
	sent.HostID, sent.RemoteID, sent.Link, sent.To, sent.SentBy = h.ID, out.ID, out.Link, m.in.To, m.sentBy
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, m.owner, sharingdomain.EventCopyChanged, m.artifactID, sent.ID, sent.CreatedAt)
	})
	if err != nil {
		return SentCopy{}, err
	}
	return sentView(sent, h.Name, latest, sharingdomain.Seen{Invited: out.State == sharingdomain.CopyInvited}), nil
}

// delivered is where a person copy went: an account here, or an invite.
type delivered struct {
	person kernel.OwnerID
	mail   *account.Mail
}

// deliver stores a copy for a person (an account here, or an invite) and
// applies their consent (R60–R64). A blocked sender's copy is stored but
// never shown, so the sender can't tell (R72).
func (s *Service) deliver(ctx context.Context, r Repo, rec *recorder, c *Copy, to target) (delivered, error) {
	now := s.d.Clock.Now()
	if err := r.LockOwner(ctx, c.Owner); err != nil {
		return delivered{}, err
	}
	n, err := r.CountPersonCopiesSince(ctx, c.Owner, now.Add(-time.Hour))
	if err != nil {
		return delivered{}, err
	}
	if n >= sharingdomain.SendsPerHour {
		return delivered{}, kernel.Forbidden("you sent %d copies to people in the last hour, the most allowed", sharingdomain.SendsPerHour).
			WithFix("wait an hour and send again")
	}
	p := to.person
	if p.Owner == c.Owner {
		return delivered{}, kernel.Invalid("that's you").WithFix("save a copy for yourself instead")
	}
	if err := r.CreateCopy(ctx, c); err != nil {
		return delivered{}, err
	}
	if p.Owner == "" {
		m, err := s.invite(ctx, r, c, to)
		return delivered{mail: m}, err
	}
	return delivered{person: p.Owner}, s.reach(ctx, r, rec, c, p, now)
}

// reach adds person p as the copy's recipient, as their consent decides.
func (s *Service) reach(ctx context.Context, r Repo, rec *recorder, c *Copy, p sharingdomain.Profile, now time.Time) error {
	contact, err := r.IsContact(ctx, p.Owner, c.Owner)
	if err != nil {
		return err
	}
	blocked, err := r.IsBlocked(ctx, p.Owner, c.Owner)
	if err != nil {
		return err
	}
	d := sharingdomain.Deliver(p, contact, blocked)
	if err := r.CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, p.Owner, d, blocked, now)); err != nil {
		return err
	}
	switch d {
	case sharingdomain.Accept:
		return rec.add(ctx, p.Owner, eventlogdomain.EventCopyShared, c.Origin.ArtifactID, c.ID, now)
	case sharingdomain.AsRequest:
		return rec.add(ctx, p.Owner, sharingdomain.EventShareRequested, "", c.ID, now)
	}
	return nil
}

// target is who a copy goes to, found before its transaction: an account
// here, or an email address with no account (an invite), with whether that
// address stopped all invites.
type target struct {
	person  sharingdomain.Profile
	email   string
	stopped bool
}

// findPerson resolves @handle or email to an account here. Only a verified
// email matches an account: a pending address is treated as unclaimed and
// gets an invite, never a copy delivered to someone else's account. The
// account context is read here, outside the transaction that stores the copy.
func (s *Service) findPerson(ctx context.Context, to string) (target, error) {
	if !strings.Contains(to, "@") || strings.HasPrefix(to, "@") {
		h := strings.TrimPrefix(to, "@")
		p, err := s.d.Store.ProfileByHandle(ctx, strings.ToLower(h))
		if kernel.Is(err, kernel.KindNotFound) {
			return target{}, kernel.NotFound("nobody is @%s on %s", h, s.server()).WithFix("check the handle, or send to their email")
		}
		return target{person: p}, err
	}
	email, err := sharingdomain.NormalEmail(to)
	if err != nil {
		return target{}, err
	}
	a, err := s.d.Accounts.ByEmail(ctx, email)
	if kernel.Is(err, kernel.KindNotFound) {
		stopped, err := s.d.Accounts.InvitesStopped(ctx, email)
		return target{email: email, stopped: stopped}, err
	}
	if err != nil {
		return target{}, err
	}
	p, err := s.d.Store.GetProfile(ctx, a.ID)
	return target{person: p}, err
}

// seen is what the sender may learn of a person copy held here (R72).
func (s *Service) seen(ctx context.Context, sent *sharingdomain.Sent) (sharingdomain.Seen, error) {
	if sent.CopyID == "" || sent.Removed() {
		return sharingdomain.Seen{}, nil
	}
	if sent.Recipient == "" {
		open, err := s.d.Store.OpenShareInviteFor(ctx, sent.CopyID, s.d.Clock.Now())
		return sharingdomain.Seen{Invited: open}, err
	}
	rc, err := s.d.Store.GetRecipient(ctx, sent.CopyID, sent.Recipient)
	if err != nil {
		return sharingdomain.Seen{}, err
	}
	contact, err := s.d.Store.IsContact(ctx, sent.Recipient, sent.Owner)
	// A copy that arrived accepted (they always accepted from the sender
	// then) stays delivered when they later go back to Ask first; one that
	// arrived as a request stays pending whatever they answered.
	delivered := rc.State == sharingdomain.ShareAccepted && rc.Prev == ""
	return sharingdomain.Seen{Opened: !rc.OpenedAt.IsZero(), Contact: contact, Pending: !contact && !delivered}, err
}

// TakeBackFrom takes back everything you sent one person here (R79).
func (s *Service) TakeBackFrom(ctx context.Context, owner kernel.OwnerID, person string) error {
	sent, err := s.d.Store.ListSentTo(ctx, owner, kernel.OwnerID(person))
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
