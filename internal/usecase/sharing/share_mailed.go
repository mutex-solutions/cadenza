package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Giving an artifact to an email address (share_give.go).

// giveEmail gives to an address. The link that is mailed stands for the
// address until somebody comes in by it, whether or not it has an account.
func (s *Service) giveEmail(ctx context.Context, r Repo, rec *recorder, g giving) (gift, error) {
	had, err := s.personOn(ctx, r, g.artifactID, g.to.person.Owner, g.now)
	if err != nil {
		return gift{}, err
	}
	if with, found, err := s.mailedBefore(ctx, r, &had, g); found || err != nil {
		return gift{with: with}, err
	}
	if err := s.roomToMail(ctx, r, g); err != nil {
		return gift{}, err
	}
	link, token, err := s.mailLink(ctx, r, g)
	if err != nil {
		return gift{}, err
	}
	line := g.line(librarydomain.TracePersonInvited)
	line.LinkID = link.ID
	if err := s.gave(ctx, r, rec, g, line); err != nil {
		return gift{}, err
	}
	p, reaches, err := s.askByMail(ctx, r, rec, had, g, &link)
	if err != nil {
		return gift{}, err
	}
	stands := standsAs(&p, &link, g.now)
	stands.token, stands.linkID = token, link.ID
	return gift{with: s.mailedWith(ctx, &link), mail: reaches, stands: stands}, nil
}

// mailedBefore answers for an address the owner's list has already.
func (s *Service) mailedBefore(ctx context.Context, r Repo, had *SharePerson, g giving) (with SharedWith, found bool, err error) {
	links, err := r.ListMailedLinks(ctx, g.owner, g.artifactID)
	if err != nil {
		return with, false, err
	}
	for i := range links {
		l := &links[i]
		if s.addressOf(ctx, l.SentToSealed, l.ID) != g.to.email {
			continue
		}
		if l.waits(g.now) {
			return s.mailedWith(ctx, l), true, sameRole(l.Role, g.role)
		}
		if l.UsedBy != "" && l.UsedBy == had.Person && had.State == librarydomain.ShareIn {
			before, err := s.givenBefore(ctx, r, had, g)
			return before.with, true, err
		}
	}
	return with, false, nil
}

// roomToMail refuses one more invitation by email than a day has, for an
// address that has an account too, or the limit would tell; then as room.
func (s *Service) roomToMail(ctx context.Context, r Repo, g giving) error {
	invites, err := r.CountShareInvitesSince(ctx, g.owner, g.now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	if err := s.d.Invites.Check(g.to.email, invites, s.limits(g.owner).ShareInvitesPerDay); err != nil {
		return err
	}
	return s.room(ctx, r, g)
}

// mailLink makes the link for g's address, with the invite that counts it,
// lets the address stop all emails and opens it (invites.go).
func (s *Service) mailLink(ctx context.Context, r Repo, g giving) (l MailedLink, token string, err error) {
	if s.d.Sealer == nil {
		return l, "", kernel.Conflict("this server can't invite by email").WithFix("share with their @handle")
	}
	id := kernel.NewID(sharingdomain.PrefixShareLink)
	inv, token := sharingdomain.NewInvite(g.owner, g.to.email, id, g.now)
	inv.ExpiresAt = g.ends
	if g.to.stopped {
		inv.ExpiresAt = g.now
	}
	if err := r.CreateShareInvite(ctx, inv); err != nil {
		return l, "", err
	}
	l = MailedLink{ID: id, Owner: g.owner, ArtifactID: g.artifactID, Role: g.role, TokenHash: inv.TokenHash, AddressSealed: s.d.Sealer.Seal(token, id),
		SentToSealed: s.d.Sealer.Seal(g.to.email, id), EndsAt: g.ends, CreatedAt: g.now}
	return l, token, r.CreateMailedLink(ctx, l)
}

// askByMail asks the account behind an address, if there is one and it didn't
// stop all invites; p is their row then, and reaches whether the email goes out.
func (s *Service) askByMail(ctx context.Context, r Repo, rec *recorder, had SharePerson, g giving, l *MailedLink) (p SharePerson, reaches bool, err error) {
	if g.to.person.Owner == "" || g.to.stopped {
		return p, true, nil
	}
	if had.State == librarydomain.ShareIn {
		return had, true, nil // the link gives them its role, if that is more
	}
	if had.open(g.now) {
		// Invited by their handle already: one answer is for both, and gives the
		// higher role (acceptOriginal). The line of their handle stays as it is,
		// with its own end (stillMailed), or it would tell whose address this is.
		had.LinkID, had.SentToSealed = l.ID, l.SentToSealed
		if had.CameBy == CameByEmail && had.EndsAt.Before(l.EndsAt) {
			had.EndsAt = l.EndsAt
		}
		return had, had.State == librarydomain.ShareInvited && had.Role != g.role, r.PutSharePerson(ctx, had)
	}
	p = g.row(CameByEmail)
	p.LinkID, p.SentToSealed = l.ID, l.SentToSealed
	reaches, err = s.ask(ctx, r, rec, &p, had, g)
	return p, reaches, err
}

// mailedWith is the line of an address in the owner's list.
func (s *Service) mailedWith(ctx context.Context, l *MailedLink) SharedWith {
	return SharedWith{To: s.addressOf(ctx, l.SentToSealed, l.ID), Role: l.Role, State: librarydomain.ShareInvited, CameBy: CameByEmail, LinkID: l.ID,
		At: kernel.Millis(l.CreatedAt), TakenDown: s.linkIsDown(l.ID)}
}

// addressOf is an address sealed for a link, "" when it can't be read: the
// key is another one after an import into another server.
func (s *Service) addressOf(ctx context.Context, hidden, linkID string) string {
	if hidden == "" || linkID == "" || s.d.Sealer == nil {
		return ""
	}
	to, err := s.d.Sealer.Open(hidden, linkID)
	if err != nil {
		s.log.ErrorContext(ctx, "the address of an invitation can't be read", "link", linkID, "error", err)
	}
	return to
}
