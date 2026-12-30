package sharing

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Telling people about a public page. The page opens for anybody with its
// address; who is told also gets an email with it, and the page in Shared with
// you, with the same consent as a copy. Its host does it: the accounts are there.

// TellPage tells one person about a public page of the owner's.
func (s *Service) TellPage(ctx context.Context, owner kernel.OwnerID, id string, in PageTellInput) (PageTold, error) {
	ctx, endAction := s.action(ctx, owner)
	defer endAction()
	sent, err := s.page(ctx, owner, id)
	if err != nil {
		return PageTold{}, err
	}
	if sent.Audience != sharingdomain.AudiencePublic {
		return PageTold{}, kernel.Invalid("this is a copy by link: people are told about public pages").WithFix("give them the link")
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
	// A remote host checks the key holder, not the sender here. Check
	// before contacting it, without holding the lock across the network.
	conn := Conn{URL: h.URL, Key: h.Key}
	if s.isHere(h.URL) {
		conn.localSender = owner
	} else {
		if err := s.d.Store.InTx(ctx, func(r Repo) error { return lockPageSender(ctx, r, owner, "") }); err != nil {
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
	out, err := s.pageRemote(conn).TellPage(ctx, conn, sent.RemoteID, in)
	if err != nil {
		return PageTold{}, err
	}
	out.To = in.To // what the owner typed, whatever another host answers
	if !s.isHere(h.URL) {
		out.person = "" // an account of the other host is nobody here
	}
	return out, s.traceTold(context.WithoutCancel(ctx), sent, out)
}

func lockPageSender(ctx context.Context, r Repo, owner, sender kernel.OwnerID) error {
	if sender != "" && sender != owner {
		if err := library.LockBoth(ctx, r, owner, sender); err != nil {
			return err
		}
		if err := r.CheckAccount(ctx, sender); err != nil {
			return err
		}
	} else if err := r.LockOwner(ctx, owner); err != nil {
		return err
	}
	return r.CheckAccount(ctx, owner)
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
	return s.receiveTell(ctx, k, id, in, "")
}

func (s *Service) receiveTell(ctx context.Context, k *sharingdomain.HostKey, id string, in PageTellInput, sender kernel.OwnerID) (PageTold, error) {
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
		if err := lockPageSender(ctx, r, k.Owner, sender); err != nil {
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
	told := PageTold{To: to, State: state, NoMail: s.noMail()}
	if !person.byEmail {
		told.person = person.person.Owner
	}
	return told, nil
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

// tell tells to about c. An address (a handle or an email) not used for this
// page before counts as a send, and one used before as telling again. Both hold
// for every address, whoever has it and whatever they did with the page.
func (s *Service) tell(ctx context.Context, r Repo, rec *recorder, c *Copy, to target, as string) (state string, d delivered, err error) {
	person := to.person.Owner
	if person == c.Owner {
		return "", d, kernel.Invalid("that's you").WithFix("copy the link instead")
	}
	if !to.byEmail {
		if err := notBlockedBy(ctx, r, c.Owner, person); err != nil {
			return "", d, err
		}
	}
	now := s.d.Clock.Now()
	before, waits, err := toldBefore(ctx, r, c, to, now)
	if err != nil {
		return "", d, err
	}
	n := news{invitedAt: now}
	if before {
		err = s.checkAgain(c.Owner)
	} else {
		n.token, err = s.tellFirst(ctx, r, c, to, now)
	}
	if err != nil {
		return "", d, err
	}
	if person != "" {
		if n.shown, err = s.showPage(ctx, r, rec, c, to.person, now); err != nil {
			return "", d, err
		}
		n.shown = n.shown && !waits // an invite that waits at their address has the link already
	}
	if !to.byEmail && !before {
		if err = r.TellByHandle(ctx, c.ID, person, now); err != nil {
			return "", d, err
		}
	}
	from, err := s.goLive(ctx, r, c.Owner, as)
	if err != nil {
		return "", d, err
	}
	state = sharingdomain.CopySent
	if to.byEmail {
		state = sharingdomain.CopyInvited
	}
	d, err = s.deliveredTo(ctx, r, from, c, to, n)
	return state, d, err
}

// tellFirst counts an address not used for c before, and returns the token of
// the invite an email gets when nobody has it.
func (s *Service) tellFirst(ctx context.Context, r Repo, c *Copy, to target, now time.Time) (token string, err error) {
	if err := s.checkHour(ctx, r, c.Owner, now); err != nil || !to.byEmail {
		return "", err
	}
	return s.invite(ctx, r, c, to, now)
}

// toldBefore reports whether to was used for c before: an email for as long as
// an invite to it lasts. waits is whether an invite is open at their address.
func toldBefore(ctx context.Context, r Repo, c *Copy, to target, now time.Time) (before, waits bool, err error) {
	if to.email != "" {
		if waits, err = r.OpenCopyInviteTo(ctx, c.ID, to.email, now); err != nil {
			return false, false, err
		}
	}
	if to.byEmail {
		before, err = r.AskedCopyInvite(ctx, c.ID, to.email, now.Add(-sharingdomain.InviteTTL))
		return before, waits, err
	}
	had, err := r.GetPageReader(ctx, c.ID, to.person.Owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, waits, nil
	}
	return err == nil && !had.ToldAt.IsZero(), waits, err
}

// checkAgain counts one more telling again, and refuses it when owner's hour of
// those is used up.
func (s *Service) checkAgain(owner kernel.OwnerID) error {
	if limit := s.limits(owner).RepeatPerHour; limit > 0 && s.toldAgain.takeUpTo(owner, limit) != nil {
		return kernel.Forbidden("you told people again %d times in the last hour, the most allowed", limit).
			WithFix("wait an hour and tell them again")
	}
	return nil
}

// checkHour refuses to tell one more person when owner's hour is used up.
func (s *Service) checkHour(ctx context.Context, r Repo, owner kernel.OwnerID, now time.Time) error {
	n, err := sentThisHour(ctx, r, owner, now)
	if err != nil {
		return err
	}
	if limit := s.limits(owner).CopiesPerHour; limit > 0 && n >= limit {
		return kernel.Forbidden("you sent to %d people in the last hour, the most allowed", limit).
			WithFix("wait an hour and tell them again")
	}
	return nil
}

// checkPublishHour refuses one more public page when owner's hour is used up.
// The caller holds owner's lock.
func (s *Service) checkPublishHour(ctx context.Context, r Repo, owner kernel.OwnerID, now time.Time) error {
	n, err := sentThisHour(ctx, r, owner, now)
	if err != nil {
		return err
	}
	if limit := s.limits(owner).CopiesPerHour; limit > 0 && n >= limit {
		return kernel.Forbidden("you published and sent %d times in the last hour, the most allowed", limit).
			WithFix("wait an hour and publish again")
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
	st, err := r.Standing(ctx, p.Owner, c.Owner)
	if err != nil {
		return false, err
	}
	d := sharingdomain.Deliver(p, st.Contact, st.Closed())
	if had != nil && d == sharingdomain.Drop {
		return false, nil // it stays hidden, and the row keeps what Undo brings back
	}
	rc := sharingdomain.NewRecipient(c.ID, p.Owner, d, st.Closed(), now)
	rc.Page = true
	if err := r.SavePageReader(ctx, c.Owner, rc); err != nil {
		return false, err
	}
	return rc.Visible(), tellArrived(ctx, rec, c, rc, d, now)
}
