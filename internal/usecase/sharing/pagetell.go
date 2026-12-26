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
func (s *Service) TellPage(ctx context.Context, owner kernel.OwnerID, id string, in PageTellInput) (PageTold, error) {
	sent, err := s.page(ctx, owner, id)
	if err != nil {
		return PageTold{}, err
	}
	if in.To, err = whom(in.To); err != nil {
		return PageTold{}, err
	}
	h, err := s.host(ctx, s.d.Store, owner, sent.HostID)
	if err != nil {
		return PageTold{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return PageTold{}, err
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
	return s.pageRemote(conn).TellPage(ctx, conn, sent.RemoteID, in)
}

func whom(to string) (string, error) {
	if to = strings.TrimSpace(to); to == "" {
		return "", kernel.Invalid("say who to tell").WithFix("give an email or a @handle")
	}
	return to, nil
}

// ReceiveTell tells one person here about a public copy k made. Asked again
// it tells nobody twice, and the answer never says how the person answered.
// The person sees who tells them, so a kept handle goes live as with a copy.
func (s *Service) ReceiveTell(ctx context.Context, k *sharingdomain.HostKey, id string, in PageTellInput) (PageTold, error) {
	if err := s.requirePublic(); err != nil {
		return PageTold{}, err
	}
	if err := s.checkActive(k.Owner); err != nil {
		return PageTold{}, err
	}
	to, err := whom(in.To)
	if err != nil {
		return PageTold{}, err
	}
	// Before anybody is looked up, so a key can't ask who has an account
	// with a page that isn't its own.
	if _, err := s.openPage(ctx, s.d.Store, k, id); err != nil {
		return PageTold{}, err
	}
	person, err := s.findPerson(ctx, k.Owner, to)
	if err != nil {
		return PageTold{}, err
	}
	if err := s.canReceive(to, person); err != nil {
		return PageTold{}, err
	}
	if _, err := s.keep(ctx, k.Owner, ""); err != nil {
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
		state, d, err = s.tell(ctx, r, rec, c, person, in.As)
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
func (s *Service) tell(ctx context.Context, r Repo, rec *recorder, c *Copy, to target, as string) (state string, d delivered, err error) {
	if to.person.Owner == c.Owner {
		return "", d, kernel.Invalid("that's you").WithFix("copy the link instead")
	}
	invited := false
	if to.email != "" {
		if invited, err = r.OpenCopyInviteTo(ctx, c.ID, to.email, s.d.Clock.Now()); err != nil {
			return "", d, err
		}
	}
	token, shown := "", false
	if to.person.Owner == "" {
		token, err = s.tellAddress(ctx, r, c, to, invited)
	} else {
		shown, err = s.tellAccount(ctx, r, rec, c, to.person)
	}
	if err != nil {
		return "", d, err
	}
	from, err := s.goLive(ctx, r, c.Owner, as)
	if err != nil {
		return "", d, err
	}
	// An invite that waits at their address has the link already.
	d = s.deliveredTo(ctx, from, c, to, token, shown && !invited)
	if to.person.Owner == "" && (invited || token != "") {
		return sharingdomain.CopyInvited, d, nil
	}
	return sharingdomain.CopySent, d, nil
}

// tellAddress invites an address without an account, unless an invite waits
// there. It returns the token of the invite, "" for none.
func (s *Service) tellAddress(ctx context.Context, r Repo, c *Copy, to target, invited bool) (token string, err error) {
	if invited {
		return "", nil
	}
	if err := checkHour(ctx, r, c.Owner, s.d.Clock.Now()); err != nil {
		return "", err
	}
	return s.invite(ctx, r, c, to)
}

// tellAccount puts c into p's Shared with you, and reports whether they see
// something new. Only the first time counts and can be refused: a limit that also held
// for telling again would say who removed the page or blocked its owner.
func (s *Service) tellAccount(ctx context.Context, r Repo, rec *recorder, c *Copy, p sharingdomain.Profile) (shown bool, err error) {
	now := s.d.Clock.Now()
	_, err = r.GetPageReader(ctx, c.ID, p.Owner)
	if kernel.Is(err, kernel.KindNotFound) {
		err = checkHour(ctx, r, c.Owner, now)
	}
	if err != nil {
		return false, err
	}
	return s.showPage(ctx, r, rec, c, p, now)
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
