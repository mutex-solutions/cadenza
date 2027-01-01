package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// invite records that c goes to an email address, and returns the token its
// email carries. An address with an account, or that stopped all invites, gets
// no invite and "". Every address counts and is limited the same.
func (s *Service) invite(ctx context.Context, r Repo, c *Copy, to target, now time.Time) (token string, err error) {
	n, err := r.CountShareInvitesSince(ctx, c.Owner, now.Add(-24*time.Hour))
	if err != nil {
		return "", err
	}
	if err := s.d.Invites.Check(to.email, n, s.limits(c.Owner).ShareInvitesPerDay); err != nil {
		return "", err
	}
	if to.person.Owner != "" || to.stopped {
		return "", r.CreateShareInvite(ctx, sharingdomain.NewAsked(c.Owner, to.email, c.ID, now))
	}
	inv, token := sharingdomain.NewInvite(c.Owner, to.email, c.ID, now)
	return token, r.CreateShareInvite(ctx, inv)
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
	var original *SharePerson
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		inv, err := openInvite(ctx, r, token, a.Email, now)
		if err != nil {
			return err
		}
		if err := r.CheckAccount(ctx, owner); err != nil {
			return err
		}
		if kernel.HasPrefix(inv.CopyID, sharingdomain.PrefixShareLink) {
			original, err = s.claimOriginal(ctx, r, rec, inv, owner, now)
			return err
		}
		return s.collectCopy(ctx, r, rec, inv, owner, now)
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
	if original != nil {
		// Whatever waits from somebody with no handle isn't shown yet.
		if named, err := s.named(ctx, s.d.Store, original.Owner); err != nil || !named {
			return SharedList{Items: []SharedItem{}}, err
		}
		it, err := s.originalItem(ctx, original)
		return SharedList{Items: []SharedItem{it}}, err
	}
	return s.Shared(ctx, owner, "")
}

func errInviteClosed() error {
	return kernel.NotFound("this invite is no longer open").WithFix("ask the sender to send it again")
}

// InviteLook is what an invitation says to whoever has its link: who sent it
// and until when it opens, as its email does. It never tells the title or whom
// it is for.
type InviteLook struct {
	From    Person
	Expires time.Time
}

// LookInvite is an invite that can be collected by the one it is for, from a
// sender who isn't suspended, while neither blocked the other. The error of one
// that ran out has ReasonExpired, unless its address stopped all invites: then
// nobody can send it again. viewer is "" for somebody who is not signed in; who
// was blocked by the sender reads the name and handle they knew.
func (s *Service) LookInvite(ctx context.Context, viewer kernel.OwnerID, token string) (InviteLook, error) {
	inv, err := s.d.Store.ShareInviteByHash(ctx, kernel.HashSecret(token))
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return InviteLook{}, err
	}
	now := s.d.Clock.Now()
	if err != nil || !inv.Open(now) && !inv.Expired(now) {
		return InviteLook{}, errInviteClosed()
	}
	if inv.Open(now) {
		return s.lookOpen(ctx, viewer, inv, now)
	}
	stopped, err := s.d.Accounts.InvitesStopped(ctx, inv.Email)
	if err != nil {
		return InviteLook{}, err
	}
	if stopped {
		return InviteLook{}, errInviteClosed()
	}
	return InviteLook{}, errInviteExpired()
}

func (s *Service) lookOpen(ctx context.Context, viewerID kernel.OwnerID, inv *sharingdomain.Invite, now time.Time) (InviteLook, error) {
	there, err := s.brings(ctx, s.d.Store, inv, now)
	if err != nil {
		return InviteLook{}, err
	}
	if there {
		there, err = s.standsBetween(ctx, inv)
	}
	if err != nil {
		return InviteLook{}, err
	}
	if !there || s.suspended(inv.Sender) {
		return InviteLook{}, errInviteClosed()
	}
	p, err := s.profileFor(ctx, viewerID, inv.Sender)
	if err != nil {
		return InviteLook{}, err
	}
	if viewerID == "" {
		p.Name = inv.SenderName
		p.Handle = mailHandle(p.Handle)
	} else if viewerID != inv.Sender && mailHandle(p.Handle) == "" && p.Handle != "" {
		standing, err := s.d.Store.Standing(ctx, viewerID, inv.Sender)
		if err != nil {
			return InviteLook{}, err
		}
		if !standing.Contact {
			p.Handle = ""
		}
	}
	p.Name = p.MailName()
	v := viewer{server: s.server()}
	return InviteLook{From: v.person(p), Expires: inv.ExpiresAt}, nil
}

// standsBetween reports whether neither the sender of inv nor the account that
// has its address blocked the other. An address without an account blocks nobody.
func (s *Service) standsBetween(ctx context.Context, inv *sharingdomain.Invite) (bool, error) {
	a, err := s.d.Accounts.ByEmail(ctx, inv.Email)
	if kernel.Is(err, kernel.KindNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	blocked, err := eitherBlocks(ctx, s.d.Store, a.ID, inv.Sender)
	return err == nil && !blocked, err
}

// brings reports whether an open invite still brings something: its copy was
// not removed, or its artifact neither taken back nor closed by an admin, and
// no admin took down the copy or the link itself. A
// link that was used leads only who used it to the artifact: while they are in,
// also once Unpublish switched it off, and after they left while it is open.
func (s *Service) brings(ctx context.Context, r Repo, inv *sharingdomain.Invite, now time.Time) (bool, error) {
	if !kernel.HasPrefix(inv.CopyID, sharingdomain.PrefixShareLink) {
		c, err := s.copyThere(ctx, r, inv.CopyID)
		return c != nil, err
	}
	return s.linkBrings(ctx, r, inv.CopyID, now)
}

// copyThere is a copy, nil once it was removed or an admin took it down.
func (s *Service) copyThere(ctx context.Context, r Repo, id string) (*Copy, error) {
	c, err := r.GetCopy(ctx, id)
	if err != nil || c.Removed() || s.TakenDown(c) {
		return nil, unlessGone(err)
	}
	return c, nil
}

// linkBrings is brings for the link in an email about an artifact.
func (s *Service) linkBrings(ctx context.Context, r Repo, id string, now time.Time) (bool, error) {
	if s.linkIsDown(id) {
		return false, nil
	}
	l, err := r.GetMailedLink(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if down, err := r.ArtifactDown(ctx, l.Owner, l.ArtifactID); err != nil || down {
		return false, err
	}
	if l.waits(now) {
		return true, nil
	}
	p, err := s.personOn(ctx, r, l.ArtifactID, l.UsedBy, now)
	if err != nil || p.State == librarydomain.ShareIn {
		return err == nil, err
	}
	if p.State == librarydomain.ShareRemoved || !l.leadsBack(l.UsedBy, now) {
		return false, nil
	}
	blocked, err := eitherBlocks(ctx, r, l.UsedBy, l.Owner)
	return err == nil && !blocked, err
}

func errInviteExpired() error {
	return kernel.NotFound("this invitation expired").WithFix("ask the sender to send it again").WithReason(kernel.ReasonExpired)
}

// openInvite is the invite with this token, still open and for this address.
func openInvite(ctx context.Context, r Repo, token, email string, now time.Time) (*sharingdomain.Invite, error) {
	inv, err := r.ShareInviteByHash(ctx, kernel.HashSecret(token))
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if err == nil && inv.Expired(now) {
		return nil, errInviteExpired()
	}
	if err != nil || !inv.Open(now) {
		return nil, errInviteClosed()
	}
	if !inv.For(email) {
		return nil, kernel.Forbidden("this was sent to another address").WithReason(kernel.ReasonOtherAddress).
			WithFix("sign in to the account with the address the email came to; a new address there has to be confirmed first")
	}
	return inv, nil
}

// collectCopy gives owner what an invite to a copy or a page brought.
func (s *Service) collectCopy(ctx context.Context, r Repo, rec *recorder, inv *sharingdomain.Invite, owner kernel.OwnerID, now time.Time) error {
	if err := r.LockOwner(ctx, inv.Sender); err != nil {
		return err
	}
	c, err := r.GetCopy(ctx, inv.CopyID)
	if err != nil {
		return err
	}
	if s.TakenDown(c) {
		return takenBack()
	}
	inv.ClaimedAt = &now
	if err := r.UpdateShareInvite(ctx, inv); err != nil {
		return err
	}
	return s.arrives(ctx, r, rec, inv.CopyID, owner, now)
}

// arrives puts a copy or a page among what waits for owner, once.
func (s *Service) arrives(ctx context.Context, r Repo, rec *recorder, copyID string, owner kernel.OwnerID, now time.Time) error {
	c, err := r.GetCopy(ctx, copyID)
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
	// It may wait for them already (waiting.go).
	if _, err := r.GetRecipient(ctx, c.ID, owner); !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	st, err := r.Standing(ctx, p.Owner, c.Owner)
	if err != nil {
		return err
	}
	_, err = c.reach(ctx, r, rec, reader{p, st}, now, nil)
	return err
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
	return s.d.Accounts.StopInvitesTo(ctx, inv.Email)
}
