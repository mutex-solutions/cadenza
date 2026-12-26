package sharing

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Telling people about a public page. The page opens for anybody with its
// address; who is told also gets an email with it, and the page in Shared with
// you, with the same consent as a copy. Its host does it: the accounts are there.

// TellPage tells one person about a public page of the owner's.
func (s *Service) TellPage(ctx context.Context, owner kernel.OwnerID, id, to string) (PageTold, error) {
	sent, err := s.page(ctx, owner, id)
	if err != nil {
		return PageTold{}, err
	}
	if to, err = whom(to); err != nil {
		return PageTold{}, err
	}
	h, err := s.host(ctx, s.d.Store, owner, sent.HostID)
	if err != nil {
		return PageTold{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return PageTold{}, err
	}
	if s.isHere(h.URL) {
		if err := s.senderNamed(ctx, owner); err != nil {
			return PageTold{}, err
		}
	}
	can, err := s.hostCan(ctx, h)
	if err != nil {
		return PageTold{}, err
	}
	if !can.Tell {
		return PageTold{}, kernel.Conflict("%s is an older server: it can't tell people about a page", h.Name).
			WithFix("send them the link yourself, or ask for an upgrade of %s", h.Name).WithReason(kernel.ReasonOldHost)
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	return s.pageRemote(conn).TellPage(ctx, conn, sent.RemoteID, to)
}

func whom(to string) (string, error) {
	if to = strings.TrimSpace(to); to == "" {
		return "", kernel.Invalid("say who to tell").WithFix("give an email or a @handle")
	}
	return to, nil
}

// ReceiveTell tells one person here about a public copy k made. Asked again
// it tells nobody twice, and the answer never says how the person answered.
func (s *Service) ReceiveTell(ctx context.Context, k *sharingdomain.HostKey, id, to string) (PageTold, error) {
	if err := s.requirePublic(); err != nil {
		return PageTold{}, err
	}
	if err := s.checkActive(k.Owner); err != nil {
		return PageTold{}, err
	}
	to, err := whom(to)
	if err != nil {
		return PageTold{}, err
	}
	// Before anybody is looked up, so a key can't ask who has an account
	// with a page that isn't its own.
	if _, err := s.openPage(ctx, s.d.Store, k, id); err != nil {
		return PageTold{}, err
	}
	person, err := s.findPerson(ctx, to)
	if err != nil {
		return PageTold{}, err
	}
	if err := s.canReceive(to, person); err != nil {
		return PageTold{}, err
	}
	var state string
	var d delivered
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, k.Owner); err != nil {
			return err
		}
		c, err := s.openPage(ctx, r, k, id)
		if err != nil {
			return err
		}
		state, d, err = s.tell(ctx, r, rec, c, person)
		return err
	})
	if err != nil {
		return PageTold{}, err
	}
	s.mailTo(ctx, d)
	return PageTold{To: to, State: state, NoMail: s.noMail()}, nil
}

// openPage is a public copy k made that opens right now.
func (s *Service) openPage(ctx context.Context, r Repo, k *sharingdomain.HostKey, id string) (*Copy, error) {
	c, err := s.keyCopy(ctx, r, k, id)
	switch {
	case err != nil:
		return nil, err
	case c.Audience != sharingdomain.AudiencePublic:
		return nil, kernel.Invalid("people are told about a public copy only")
	case s.TakenDown(c):
		return nil, kernel.Conflict("an admin took this page down after a report, so nobody is told about it").WithFix("answer the report first")
	case c.Page.Shut(s.d.Clock.Now()):
		return nil, kernel.Conflict("this page is switched off or has ended").WithFix("switch it on or give it a later end, then tell them")
	}
	return c, nil
}

// tell tells to about c: an account here, or an address without one by an invite.
func (s *Service) tell(ctx context.Context, r Repo, rec *recorder, c *Copy, to target) (state string, d delivered, err error) {
	now := s.d.Clock.Now()
	p := to.person
	if p.Owner == c.Owner {
		return "", d, kernel.Invalid("that's you").WithFix("copy the link instead")
	}
	invited := false
	if to.email != "" {
		if invited, err = r.OpenShareInviteTo(ctx, c.ID, to.email, now); err != nil {
			return "", d, err
		}
	}
	if p.Owner == "" {
		if invited {
			return sharingdomain.CopyInvited, d, nil
		}
		if err := checkHour(ctx, r, c.Owner, now); err != nil {
			return "", d, err
		}
		if d.invite, err = s.invite(ctx, r, c, to); err != nil || d.invite == nil {
			return sharingdomain.CopySent, d, err
		}
		return sharingdomain.CopyInvited, d, nil
	}
	// Only the first time counts and can be refused: a limit that also held
	// for telling again would say who removed the page or blocked its owner.
	if _, err := r.GetPageReader(ctx, c.ID, p.Owner); kernel.Is(err, kernel.KindNotFound) {
		err = checkHour(ctx, r, c.Owner, now)
		if err != nil {
			return "", d, err
		}
	} else if err != nil {
		return "", d, err
	}
	shown, err := s.showPage(ctx, r, rec, c, p, now)
	// An invite that waits at their address has the link already.
	if err != nil || !shown || invited {
		return sharingdomain.CopySent, d, err
	}
	d.notice, err = s.notice(ctx, r, c, to)
	return sharingdomain.CopySent, d, err
}

// checkHour refuses to tell one more person when owner's hour is used up.
func checkHour(ctx context.Context, r Repo, owner kernel.OwnerID, now time.Time) error {
	n, err := sentThisHour(ctx, r, owner, now)
	if err != nil {
		return err
	}
	if n >= sharingdomain.SendsPerHour {
		return kernel.Forbidden("you sent to %d people in the last hour, the most allowed", sharingdomain.SendsPerHour).
			WithFix("wait an hour and tell them again")
	}
	return nil
}

// showPage puts c into p's Shared with you as p's consent says, unless it is
// there or they turned it down. The caller holds the sender's lock, as for reach.
func (s *Service) showPage(ctx context.Context, r Repo, rec *recorder, c *Copy, p sharingdomain.Profile, now time.Time) (shown bool, err error) {
	had, err := r.GetPageReader(ctx, c.ID, p.Owner)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return false, err
	}
	if had != nil && !had.TellAgain() {
		return false, nil
	}
	contact, blocked, err := standing(ctx, r, p.Owner, c.Owner)
	if err != nil {
		return false, err
	}
	d := sharingdomain.Deliver(p, contact, blocked)
	if had != nil && d == sharingdomain.Drop {
		return false, nil // it stays hidden, and the row keeps what Undo brings back
	}
	rc := sharingdomain.NewRecipient(c.ID, p.Owner, d, blocked, now)
	rc.Page = true
	if err := r.SavePageReader(ctx, c.Owner, rc); err != nil {
		return false, err
	}
	return rc.Visible(), tellArrived(ctx, rec, c, rc, d, now)
}
