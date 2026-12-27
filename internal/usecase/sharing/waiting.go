package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OfferWaiting puts what was shared with owner's email address among their
// requests, once they proved that the address is theirs: following the link in
// each invitation is not needed. Nothing opens before they accept, the links in
// the emails go on working, and who shared it sees no difference. The sign-in
// it follows goes on if it fails.
func (s *Service) OfferWaiting(ctx context.Context, owner kernel.OwnerID) {
	if !s.publicMode() {
		return
	}
	a, err := s.d.Accounts.Get(ctx, owner)
	if err != nil || a.Email == "" {
		return
	}
	now := s.d.Clock.Now()
	invites, err := s.d.Store.ListOpenShareInvitesTo(ctx, a.Email, now)
	if err != nil {
		s.log.WarnContext(ctx, "reading what waits for a new address failed", "error", err)
		return
	}
	for _, inv := range invites {
		err := s.tx(ctx, func(r Repo, rec *recorder) error { return s.bring(ctx, r, rec, inv, owner, now) })
		// What was taken back meanwhile is no longer there to offer.
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			s.log.WarnContext(ctx, "offering what waits for a new address failed", "invite", inv.ID, "error", err)
		}
	}
}

// bring is ClaimInvite for somebody who didn't ask for it: it leaves alone what
// they have an answer to, and brings nothing from whom they take nothing.
func (s *Service) bring(ctx context.Context, r Repo, rec *recorder, inv *sharingdomain.Invite, owner kernel.OwnerID, now time.Time) error {
	if err := r.LockOwner(ctx, inv.Sender); err != nil {
		return err
	}
	p, err := r.GetProfile(ctx, owner)
	if err != nil {
		return err
	}
	contact, blocked, err := standing(ctx, r, owner, inv.Sender)
	if err != nil || sharingdomain.Deliver(p, contact, blocked) == sharingdomain.Drop {
		return err
	}
	if known, err := wasOffered(ctx, r, inv.CopyID, owner); err != nil || known {
		return err
	}
	if kernel.HasPrefix(inv.CopyID, sharingdomain.PrefixShareLink) {
		_, err = s.claimOriginal(ctx, r, rec, inv, owner, now)
		return err
	}
	return s.arrives(ctx, r, rec, inv.CopyID, owner, now)
}

// wasOffered reports whether owner has, or had, what an invite brings.
func wasOffered(ctx context.Context, r Repo, id string, owner kernel.OwnerID) (bool, error) {
	_, err := r.GetRecipient(ctx, id, owner)
	if kernel.HasPrefix(id, sharingdomain.PrefixShareLink) {
		var l MailedLink
		if l, err = r.GetMailedLink(ctx, id); err != nil {
			return false, err
		}
		_, err = r.GetSharePerson(ctx, l.ArtifactID, owner)
	} else if kernel.Is(err, kernel.KindNotFound) {
		_, err = r.GetPageReader(ctx, id, owner)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}
