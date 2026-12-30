package sharing

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A link to an artifact, for whoever opens it. Opening it changes nothing: it
// says who shares what kind of thing, and Accept lets the account in.

func noSuchLink() error { return kernel.NotFound("no such link") }

// byShareToken is the link a token opens, whether it lets anybody in or not.
func (s *Service) byShareToken(ctx context.Context, r Repo, token string) (*OpenLink, error) {
	token = slugIn(strings.TrimSpace(token))
	if token == "" || len(token) > kernel.MaxIDBytes || !s.publicMode() {
		return nil, noSuchLink()
	}
	l, err := r.FindShareLink(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) || err == nil && (s.suspended(l.Owner) || s.isDown(shareLinkPath+l.ID)) {
		return nil, noSuchLink()
	}
	if err != nil || l.SentToSealed == "" || l.UsedBy != "" {
		return l, err
	}
	l.Stopped, err = mailStopped(ctx, r, l)
	return l, err
}

// mailStopped reports whether the invite in the email l is in ended before l
// does: both are made with the same end, and only stopping all invites changes it.
func mailStopped(ctx context.Context, r Repo, l *OpenLink) (bool, error) {
	inv, err := r.ShareInviteByHash(ctx, l.TokenHash)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil && inv.ExpiresAt.Before(l.Page.EndsAt), err
}

// lets says whether viewer may accept l now, and in whether they are in the
// artifact already. row is where they stand with it, the zero row for nowhere.
// Who was removed, or is blocked on either side, finds nothing. notTheirs is
// what sentToViewer said, asked before any transaction: it reads the account.
func (s *Service) lets(ctx context.Context, r Repo, l *OpenLink, viewer kernel.OwnerID, notTheirs error) (row SharePerson, in bool, err error) {
	if viewer == l.Owner {
		return row, false, kernel.Invalid("this is a link to your own artifact").WithFix("give it to somebody else")
	}
	if blocked, err := eitherBlocks(ctx, r, viewer, l.Owner); err != nil || blocked {
		return row, false, cmp.Or(err, noSuchLink())
	}
	if row, err = s.personOn(ctx, r, l.ArtifactID, viewer, s.d.Clock.Now()); err != nil {
		return row, false, err
	}
	switch row.State {
	case librarydomain.ShareRemoved:
		return row, false, noSuchLink()
	case librarydomain.ShareIn:
		return row, true, nil
	}
	if named, err := s.named(ctx, r, l.Owner); err != nil || !named {
		return row, false, cmp.Or(err, noSuchLink())
	}
	if err := s.linkOpen(l, viewer); err != nil {
		return row, false, err
	}
	if notTheirs != nil {
		return row, false, notTheirs
	}
	return row, false, roomFor(ctx, r, l.Owner, l.ArtifactID, viewer, s.d.Clock.Now())
}

// roomFor refuses somebody who comes by a link to an artifact that has the most
// people allowed.
func roomFor(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string, person kernel.OwnerID, now time.Time) error {
	n, err := places(ctx, r, owner, artifactID, person, now)
	if err == nil && n >= sharingdomain.MaxPeople {
		err = kernel.Invalid("%d people have this already, the most allowed", n).
			WithFix("ask who gave it to you to remove somebody first").WithReason(kernel.ReasonTooMany)
	}
	return err
}

// linkOpen refuses a link that lets nobody new in: viewer is "" for somebody
// who is not signed in.
func (s *Service) linkOpen(l *OpenLink, viewer kernel.OwnerID) error {
	if l.Stopped {
		return errOff()
	}
	switch l.State(s.d.Clock.Now()) {
	case sharingdomain.ShareLinkOff, sharingdomain.ShareLinkEnded:
		return errOff()
	case sharingdomain.ShareLinkUsed:
		// Who used it and left may come back.
		if viewer == "" || l.UsedBy != viewer {
			return errUsed()
		}
	}
	return nil
}

// sentToViewer refuses a link that was emailed to another address than the one
// viewer's account confirmed.
func (s *Service) sentToViewer(ctx context.Context, l *OpenLink, viewer kernel.OwnerID) error {
	if l.SentToSealed == "" {
		return nil
	}
	if s.d.Sealer != nil {
		to, err := s.d.Sealer.Open(l.SentToSealed, l.ID)
		if err == nil {
			a, err := s.d.Accounts.Get(ctx, viewer)
			if err != nil {
				return err
			}
			if a.Email != "" && sharingdomain.Address(a.Email) == to {
				return nil
			}
		}
	}
	return kernel.Forbidden("this was sent to another address").WithReason(kernel.ReasonOtherAddress).
		WithFix("sign in to the account with the address the email came to, or ask who sent it for a link")
}

// LookShareLink is what a link shows before Accept: who shares, what kind of
// thing, and what one may do with it; never its title. viewer is "" for
// somebody who is not signed in. For who is in already it is the artifact.
func (s *Service) LookShareLink(ctx context.Context, viewer kernel.OwnerID, token string) (SharedItem, error) {
	l, err := s.byShareToken(ctx, s.d.Store, token)
	if err != nil {
		return SharedItem{}, err
	}
	if viewer == "" {
		if named, err := s.named(ctx, s.d.Store, l.Owner); err != nil || !named {
			return SharedItem{}, cmp.Or(err, noSuchLink())
		}
		if err := s.linkOpen(l, ""); err != nil {
			return SharedItem{}, err
		}
		return s.linkItem(ctx, l, SharePerson{Role: l.Role})
	}
	notTheirs := s.sentToViewer(ctx, l, viewer)
	row, in, err := s.lets(ctx, s.d.Store, l, viewer, notTheirs)
	if err != nil {
		return SharedItem{}, err
	}
	if in {
		return s.alreadyIn(ctx, l, row, notTheirs)
	}
	row.Person, row.Role = viewer, s.roleBy(l, &row)
	return s.linkItem(ctx, l, row)
}

// alreadyIn is the artifact for somebody who had it before they opened l, and
// says when l gives others more: it doesn't raise them. A link that would let
// them not in gives nothing.
func (s *Service) alreadyIn(ctx context.Context, l *OpenLink, row SharePerson, notTheirs error) (SharedItem, error) {
	it, err := s.linkItem(ctx, l, row)
	if err == nil && notTheirs == nil && !librarydomain.RoleMay(row.Role, l.Role) && s.linkOpen(l, row.Person) == nil {
		it.LinkRole = l.Role
	}
	return it, err
}

// roleBy is the role l gives somebody who stands at row: the one the owner
// chose for them, or that of an invitation that still waits and gives more.
// A used link cannot raise a newer Can view grant.
func (s *Service) roleBy(l *OpenLink, row *SharePerson) string {
	if row.OwnerSet || l.UsedBy != "" && row.Role == librarydomain.RoleView {
		return row.Role
	}
	if row.State == librarydomain.ShareInvited && !s.over(row.EndsAt) && librarydomain.RoleMay(row.Role, l.Role) {
		return row.Role
	}
	return l.Role
}

// linkItem is the artifact l leads to for the person of row, as Shared with
// you has it: with its id and title only once they are in.
func (s *Service) linkItem(ctx context.Context, l *OpenLink, row SharePerson) (SharedItem, error) {
	v := &viewer{server: s.server()}
	if row.Person != "" {
		var err error
		if v, err = s.viewer(ctx, row.Person); err != nil {
			return SharedItem{}, err
		}
	}
	from, err := s.person(ctx, l.Owner, v)
	if err != nil {
		return SharedItem{}, err
	}
	if row.Person == "" {
		from.Name = l.SenderName
	}
	if row.Person != l.Owner && !slices.ContainsFunc(v.contacts, func(p sharingdomain.Profile) bool { return p.Owner == l.Owner }) {
		from.Name = sharingdomain.MailName(from.Name)
		from.Handle = mailHandle(from.Handle)
		if from.Name == "" && from.Handle == "" {
			from.Name = "Someone on " + from.Server
		}
	}
	it := SharedItem{What: sharingdomain.ItemOriginal, From: from, State: sharingdomain.ShareRequest, Kind: l.Kind, Role: row.Role}
	if row.State == librarydomain.ShareIn {
		it.ID, it.Title, it.State = l.ArtifactID, l.Title, sharingdomain.ShareAccepted
		it.CreatedAt, it.UpdatedAt = kernel.Millis(row.AcceptedAt), kernel.Millis(l.UpdatedAt)
	}
	return it, nil
}

// AcceptShareLink lets viewer into the artifact a link leads to. For who is in
// already nothing changes: the answer is the same, and says when the link gives
// more (alreadyIn). as is the handle the
// others will see, when viewer had none (goLive).
func (s *Service) AcceptShareLink(ctx context.Context, viewer kernel.OwnerID, token, as string) (SharedItem, error) {
	l, err := s.byShareToken(ctx, s.d.Store, token)
	if err != nil {
		return SharedItem{}, err
	}
	if _, err := s.keep(ctx, viewer, ""); err != nil {
		return SharedItem{}, err
	}
	notTheirs := s.sentToViewer(ctx, l, viewer)
	var row SharePerson
	var in bool
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := library.LockBoth(ctx, r, l.Owner, viewer); err != nil {
			return err
		}
		if err := r.CheckAccount(ctx, viewer); err != nil {
			return err
		}
		if err := holdLinked(ctx, r, &l.ShareLink); err != nil {
			return err
		}
		// Read again: under the locks nobody comes in beside a removal, a
		// block, a deletion or a link reset.
		if l, err = s.byShareToken(ctx, r, token); err != nil {
			return err
		}
		if row, in, err = s.lets(ctx, r, l, viewer, notTheirs); err != nil || in {
			return err
		}
		role, now := s.roleBy(l, &row), s.d.Clock.Now()
		if err := letInBy(ctx, r, l, viewer, role, now); err != nil {
			return err
		}
		row = SharePerson{Person: viewer, Role: role, State: librarydomain.ShareIn, AcceptedAt: now}
		if err := s.cameBy(ctx, r, rec, l, row); err != nil {
			return err
		}
		_, err = s.goLive(ctx, r, viewer, as)
		return err
	})
	if err != nil {
		return SharedItem{}, err
	}
	if in {
		return s.alreadyIn(ctx, l, row, notTheirs)
	}
	return s.linkItem(ctx, l, row)
}

// letInBy stores that viewer accepted l, using it up when it is for one person.
func letInBy(ctx context.Context, r Repo, l *OpenLink, viewer kernel.OwnerID, role string, now time.Time) error {
	if l.OnePerson && l.UsedAt.IsZero() {
		first, err := r.UseShareLink(ctx, &l.ShareLink, viewer, now)
		if err != nil {
			return err
		}
		if !first {
			return errUsed()
		}
	}
	in, err := r.AcceptShareLink(ctx, &l.ShareLink, viewer, role, now)
	if err == nil && !in {
		return noSuchLink()
	}
	return err
}

// cameBy writes the line of row's person coming in by l, stops Keep up to date when
// they may edit now, and tells both sides' apps.
func (s *Service) cameBy(ctx context.Context, r Repo, rec *recorder, l *OpenLink, row SharePerson) error {
	viewer, now := row.Person, row.AcceptedAt
	line := library.TraceLine{Owner: l.Owner, ArtifactID: l.ArtifactID, By: library.ByPerson(viewer), Action: librarydomain.TracePersonJoined, LinkID: l.ID, RoleTo: row.Role, At: now}
	if err := library.WriteTrace(ctx, r, line.About(librarydomain.SubjectPerson, string(viewer))); err != nil {
		return err
	}
	if row.Role == librarydomain.RoleEdit {
		if err := pauseSync(ctx, r, rec, l.Owner, l.ArtifactID, now); err != nil {
			return err
		}
	}
	if err := rec.add(ctx, l.Owner, sharingdomain.EventSharingChanged, l.ArtifactID, string(viewer), now); err != nil {
		return err
	}
	return rec.add(ctx, viewer, sharingdomain.EventSharedChanged, "", l.ArtifactID, now)
}
