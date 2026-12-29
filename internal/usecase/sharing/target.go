package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// target is who a copy goes to, found before its transaction: an account
// here, or an email address with no account (an invite), with whether that
// address stopped all invites. An account's email is its confirmed address,
// "" without one; it never reaches the sender.
type target struct {
	person  sharingdomain.Profile
	email   string
	byEmail bool // the sender gave the address, not a handle
	stopped bool
	// canJoin is whether somebody new gets an account by signing in, asked for
	// every address alike, with an account or without.
	canJoin bool
}

// findPerson resolves @handle or email to an account here. Only a verified
// email matches an account: a pending address is treated as unclaimed and
// gets an invite, never a copy delivered to someone else's account. The
// account context is read here, outside the transaction that stores the copy.
// A sender who names handles nobody has too often has to wait, also for one
// somebody has, or it would still tell which exist; an email still works.
// Who blocked the sender and took a new handle since is nobody under it.
func (s *Service) findPerson(ctx context.Context, sender kernel.OwnerID, to string) (target, error) {
	if !sharingdomain.ByEmail(to) {
		if err := s.nobody.take(sender); err != nil {
			return target{}, err.WithReason(kernel.ReasonNobodyTooOften)
		}
		h := strings.TrimPrefix(to, "@")
		p, err := s.byHandle(ctx, sender, strings.ToLower(h))
		if !kernel.Is(err, kernel.KindNotFound) {
			s.nobody.giveBack(sender)
		}
		if kernel.Is(err, kernel.KindNotFound) {
			return target{}, kernel.NotFound("nobody is @%s on %s", h, s.server()).WithFix("check the @name, or send to their email").WithReason(kernel.ReasonNobody)
		}
		if err != nil {
			return target{}, err
		}
		a, err := s.d.Accounts.Get(ctx, p.Owner)
		if err != nil {
			return target{}, err
		}
		return s.withMail(ctx, target{person: p, email: a.Email})
	}
	email, err := sharingdomain.NormalEmail(to)
	if err != nil {
		return target{}, err
	}
	a, err := s.d.Accounts.ByEmail(ctx, email)
	if kernel.Is(err, kernel.KindNotFound) {
		return s.withMail(ctx, target{email: email, byEmail: true})
	}
	if err != nil {
		return target{}, err
	}
	p, err := s.d.Store.GetProfile(ctx, a.ID)
	if err != nil {
		return target{}, err
	}
	return s.withMail(ctx, target{person: p, email: email, byEmail: true})
}

// byHandle is who has handle, for viewer: not found for nobody, and alike for
// who blocked viewer and took it since. Both are asked for every handle, so an
// answer takes the same time.
func (s *Service) byHandle(ctx context.Context, viewer kernel.OwnerID, handle string) (sharingdomain.Profile, error) {
	p, err := s.d.Store.ProfileByHandle(ctx, handle)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return p, err
	}
	blockers, blockersErr := s.d.Store.Blockers(ctx, viewer)
	if blockersErr != nil {
		return sharingdomain.Profile{}, blockersErr
	}
	if blockers[p.Owner].Moved {
		return sharingdomain.Profile{}, kernel.NotFound("nobody has this handle")
	}
	return p, err
}

func (s *Service) withMail(ctx context.Context, t target) (target, error) {
	if t.email == "" {
		return t, nil
	}
	var err error
	if t.stopped, err = s.d.Accounts.InvitesStopped(ctx, t.email); err != nil {
		return t, err
	}
	if t.stopped && t.byEmail && t.person.WhoCanSend != sharingdomain.SendersNobody {
		// Nothing given to the address asks them any more. What comes by their
		// handle does, and what they always accept needs no asking.
		t.person.WhoCanSend = sharingdomain.SendersContacts
	}
	if t.byEmail && s.d.NewcomersCanJoin != nil {
		t.canJoin, err = s.d.NewcomersCanJoin(ctx)
	}
	return t, err
}
