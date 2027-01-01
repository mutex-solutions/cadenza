package sharing

import (
	"cmp"
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An email about something shared may wait for its mail server. Before each try
// the questions are asked again that decided whether it is written.

// sharedEmail is an email about something shared and what it says.
type sharedEmail struct {
	account.Mail
	about *mailAbout // nil has nothing to ask about
}

// mailAbout is what an email was written from.
type mailAbout struct {
	sender kernel.OwnerID
	// person is the account it tells, "" for whoever has the address.
	person kernel.OwnerID
	// invite is the hash of its invitation's token, "" without one.
	invite string
	// copyID is the copy or page, whose page was at path.
	copyID, path string
	// artifactID is the artifact given, by the mailed link linkID if not "".
	artifactID, linkID string
	// role is the one the email names, offered what the person was asked to
	// accept then: another invitation may give more (offered).
	role, offered string
	// state is where the copy, page or artifact stood for the person, "" for
	// an address.
	state string
}

// mailOver reports whether m wouldn't be written now, all of it read at one
// moment. An error says that it can't be told. A server that sends no email
// reads nothing for it.
func (s *Service) mailOver(ctx context.Context, m *sharedEmail) (bool, error) {
	if m.about == nil || s.noMail() {
		return false, nil
	}
	ctx, end := context.WithTimeout(ctx, account.MailAsks)
	defer end()
	holds := false
	err := s.d.Store.InRead(ctx, func(r Repo) (err error) {
		holds, err = s.mailHolds(ctx, r, m.To, m.about)
		return err
	})
	return err == nil && !holds, err
}

func (s *Service) mailHolds(ctx context.Context, r Repo, to string, m *mailAbout) (bool, error) {
	err := r.CheckAccount(ctx, m.sender)
	if kernel.Is(err, kernel.KindUnauthorized) || kernel.Is(err, kernel.KindForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if stopped, err := account.AddressStopped(ctx, r, to); err != nil || stopped {
		return false, err
	}
	if m.invite != "" {
		inv, err := r.ShareInviteByHash(ctx, m.invite)
		if err != nil || !inv.Open(s.d.Clock.Now()) {
			return false, unlessGone(err)
		}
	}
	person, err := mailReader(ctx, r, to, m)
	if err != nil || person == "" && m.person != "" {
		return false, err
	}
	if m.artifactID != "" {
		return s.giftHolds(ctx, r, m, person)
	}
	return s.copyHolds(ctx, r, m, person)
}

// unlessGone is err, nil for what isn't there any more.
func unlessGone(err error) error {
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	return err
}

// mailReader is the account the email to an address reaches now, "" for none:
// also when the account it tells has another address by now.
func mailReader(ctx context.Context, r Repo, to string, m *mailAbout) (kernel.OwnerID, error) {
	a, err := r.GetAccountByEmail(ctx, to)
	if err != nil || m.person != "" && a.ID != m.person {
		return "", unlessGone(err)
	}
	return a.ID, nil
}

// takes reports whether something from sender still reaches person, "" for an
// address without an account.
func takes(ctx context.Context, r Repo, person, sender kernel.OwnerID) (bool, error) {
	if person == "" {
		return true, nil
	}
	err := r.CheckAccount(ctx, person)
	if kernel.Is(err, kernel.KindUnauthorized) || kernel.Is(err, kernel.KindForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	p, err := r.GetProfile(ctx, person)
	if err != nil {
		return false, err
	}
	st, err := r.Standing(ctx, person, sender)
	return err == nil && sharingdomain.Deliver(p, st.Contact, st.Closed()) != sharingdomain.Drop, err
}

// copyHolds is mailHolds for a copy or a public page.
func (s *Service) copyHolds(ctx context.Context, r Repo, m *mailAbout, person kernel.OwnerID) (bool, error) {
	c, err := s.copyThere(ctx, r, m.copyID)
	if err != nil || c == nil || c.Page.Shut(s.d.Clock.Now()) || c.path() != m.path {
		return false, err
	}
	if ok, err := takes(ctx, r, person, m.sender); err != nil || !ok || person == "" {
		return ok, err
	}
	reader := r.GetRecipient
	if c.Audience == sharingdomain.AudiencePublic {
		reader = r.GetPageReader
	}
	rc, err := reader(ctx, c.ID, person)
	if kernel.Is(err, kernel.KindNotFound) {
		return m.person == "", nil // the link of an invitation brings it
	}
	return err == nil && (rc.State == sharingdomain.ShareRequest || rc.State == m.state), err
}

// giftHolds is mailHolds for an artifact itself.
func (s *Service) giftHolds(ctx context.Context, r Repo, m *mailAbout, person kernel.OwnerID) (bool, error) {
	if down, err := r.ArtifactDown(ctx, m.sender, m.artifactID); err != nil || down {
		return false, unlessGone(err)
	}
	now := s.d.Clock.Now()
	p, err := s.personOn(ctx, r, m.artifactID, person, now)
	if err != nil {
		return false, err
	}
	link, err := s.linkOf(ctx, r, cmp.Or(m.linkID, p.LinkID))
	if err != nil || m.linkID != "" && (!link.waits(now) || link.Role != m.role) {
		return false, err
	}
	if p.State == librarydomain.ShareIn {
		// A link may give them more, or they were in at once.
		if m.linkID == "" && (m.state != p.State || p.Role != m.role) {
			return false, nil
		}
		blocked, err := eitherBlocks(ctx, r, person, m.sender)
		return err == nil && !blocked, err
	}
	if ok, err := takes(ctx, r, person, m.sender); err != nil || !ok {
		return false, err
	}
	return m.asks(&p, &link, now), nil
}

// asks reports whether p, who isn't in, is still asked what the email says.
func (m *mailAbout) asks(p *SharePerson, l *MailedLink, now time.Time) bool {
	if p.State == "" {
		return m.linkID != ""
	}
	if m.linkID == "" && !p.mailed() && p.Role != m.role {
		return false
	}
	return offered(p, l, now) == cmp.Or(m.offered, m.role)
}

// linkOf is the mailed link with this id, a closed one when it is gone.
func (s *Service) linkOf(ctx context.Context, r Repo, id string) (MailedLink, error) {
	closed := MailedLink{Closed: true}
	if id == "" || s.linkIsDown(id) {
		return closed, nil
	}
	l, err := r.GetMailedLink(ctx, id)
	if err != nil {
		return closed, unlessGone(err)
	}
	return l, nil
}
