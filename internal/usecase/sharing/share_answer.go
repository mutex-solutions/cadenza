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
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What a person does with somebody else's artifact they were given: accept or
// decline the invitation, block who sent it, and leave later. A decline is
// never told to the owner and has no line in the trace.

// answerable is had read again under the locks of a change to it: both
// accounts, then the artifact. It is not found once the artifact is deleted or
// taken down.
func (s *Service) answerable(ctx context.Context, r Repo, had SharePerson) (SharePerson, error) {
	if err := library.LockBoth(ctx, r, had.Owner, had.Person); err != nil {
		return SharePerson{}, err
	}
	err := r.HoldArtifact(ctx, had.Owner, had.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return SharePerson{}, missingShare()
	}
	if err != nil {
		return SharePerson{}, err
	}
	if down, err := r.ArtifactDown(ctx, had.Owner, had.ArtifactID); err != nil || down {
		return SharePerson{}, cmp.Or(err, missingShare())
	}
	return s.personOn(ctx, r, had.ArtifactID, had.Person, s.d.Clock.Now())
}

// decideOriginal answers the invitation had. The same answer again, after a
// lost one, answers the same.
//
// Everybody in an artifact is seen by the others, so accepting makes the
// person's handle live.
func (s *Service) decideOriginal(ctx context.Context, had SharePerson, in Answer) (SharedItem, error) {
	decision, reason := in.Decision, in.Reason
	accept := decision == sharingdomain.ShareAcceptOnce || decision == sharingdomain.ShareAcceptAlways
	if had.State == librarydomain.ShareIn && accept {
		return s.openedItem(ctx, had)
	}
	now := s.d.Clock.Now()
	if err := s.mayAnswer(ctx, s.d.Store, &had, now); err != nil {
		return SharedItem{}, err
	}
	if accept {
		if _, err := s.keep(ctx, had.Person, ""); err != nil {
			return SharedItem{}, err
		}
	}
	item, err := s.originalItem(ctx, &had)
	if err != nil {
		return SharedItem{}, err
	}
	answer, err := s.originalAnswer(ctx, had, decision, reason, now)
	if err != nil {
		return SharedItem{}, err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		p, err := s.stillInvited(ctx, r, had, now)
		if err != nil {
			return err
		}
		if err := answer(r, rec, p); err != nil {
			return err
		}
		if err := rec.add(ctx, p.Person, sharingdomain.EventShareDecided, "", p.ArtifactID, now); err != nil || !accept {
			return err
		}
		_, err = s.goLive(ctx, r, p.Person, in.As)
		return err
	})
	if err != nil {
		return SharedItem{}, err
	}
	if accept {
		return s.originalItem(ctx, &had)
	}
	return s.refusedItem(ctx, item, had, in)
}

// refusedItem is item after a decline or a block; a block files the report.
func (s *Service) refusedItem(ctx context.Context, item SharedItem, had SharePerson, in Answer) (SharedItem, error) {
	if in.Decision != sharingdomain.ShareBlock {
		item.State = sharingdomain.ShareDeclined
		return item, nil
	}
	item.State = sharingdomain.ShareBlocked
	return item, s.fileReport(ctx, s.originalReport(had, in.Reason))
}

// mayAnswer refuses an answer to an invitation that ended, was closed, or
// comes from somebody with no handle.
func (s *Service) mayAnswer(ctx context.Context, r Repo, p *SharePerson, now time.Time) error {
	invited, err := r.MayAnswer(ctx, p.Person, p.ArtifactID)
	if err != nil {
		return err
	}
	named, err := s.named(ctx, r, p.Owner)
	if err != nil {
		return err
	}
	if !invited || !named || !p.open(now) {
		return missingShare()
	}
	return nil
}

// stillInvited is had under the locks; not found when it was removed or closed
// meanwhile.
func (s *Service) stillInvited(ctx context.Context, r Repo, had SharePerson, now time.Time) (SharePerson, error) {
	p, err := s.answerable(ctx, r, had)
	if err != nil {
		return p, err
	}
	return p, s.mayAnswer(ctx, r, &p, now)
}

// originalAnswer is what an answer to an invitation changes, once it was
// checked; the caller holds the locks.
func (s *Service) originalAnswer(ctx context.Context, had SharePerson, decision, reason string, now time.Time) (func(Repo, *recorder, SharePerson) error, error) {
	switch decision {
	case sharingdomain.ShareAcceptOnce:
		return func(r Repo, rec *recorder, p SharePerson) error { return s.acceptOriginal(ctx, r, rec, p, now) }, nil
	case sharingdomain.ShareAcceptAlways:
		return func(r Repo, rec *recorder, p SharePerson) error { return s.acceptAlways(ctx, r, rec, p, now) }, nil
	case sharingdomain.ShareDecline:
		return func(r Repo, _ *recorder, p SharePerson) error {
			p.State, p.AcceptedAt = librarydomain.ShareDeclined, now
			return r.PutSharePerson(ctx, p)
		}, nil
	case sharingdomain.ShareBlock:
		return func(r Repo, rec *recorder, p SharePerson) error { return s.block(ctx, r, rec, p.Person, p.Owner, now) }, s.checkOriginalReason(ctx, had, reason)
	}
	return nil, kernel.Invalid("unknown answer %q", decision).WithFix("use %q, %q, %q or %q", sharingdomain.ShareAcceptOnce,
		sharingdomain.ShareAcceptAlways, sharingdomain.ShareDecline, sharingdomain.ShareBlock)
}

// openedItem is the item of an artifact the person is in already; not found
// while something closes it.
func (s *Service) openedItem(ctx context.Context, p SharePerson) (SharedItem, error) {
	if _, err := s.d.Artifacts.Resolve(ctx, library.Caller{Account: p.Person}, p.ArtifactID, librarydomain.RoleView); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return SharedItem{}, missingShare()
		}
		return SharedItem{}, err
	}
	return s.originalItem(ctx, &p)
}

// originalItem is the artifact as it stands in the person's Shared with you.
func (s *Service) originalItem(ctx context.Context, p *SharePerson) (SharedItem, error) {
	rows, err := s.listOriginals(ctx, p.Person, p.Owner)
	if err != nil {
		return SharedItem{}, err
	}
	i := slices.IndexFunc(rows, func(o SharedOriginal) bool { return o.ArtifactID == p.ArtifactID })
	if i < 0 {
		return SharedItem{}, missingShare()
	}
	v, err := s.viewer(ctx, p.Person)
	if err != nil {
		return SharedItem{}, err
	}
	from, err := s.person(ctx, p.Owner, v)
	return originalAs(rows[i], from), err
}

// acceptOriginal lets the person in, if the invitation still waits. The caller
// read p under the locks.
func (s *Service) acceptOriginal(ctx context.Context, r Repo, rec *recorder, p SharePerson, now time.Time) error {
	if p.CameBy == CameByEmail { // it may have been one by handle until that ended
		if err := r.PutSharePerson(ctx, p); err != nil {
			return err
		}
	}
	ok, err := r.AcceptShareInvite(ctx, p.Owner, p.ArtifactID, p.Person, now)
	if err != nil {
		return err
	}
	if !ok {
		return missingShare()
	}
	if err := s.takeHigher(ctx, r, &p, now); err != nil {
		return err
	}
	return joined(ctx, r, rec, p, "", now)
}

// takeHigher gives p, who has just accepted, the role of the link that was
// mailed to them as well, if that lets them do more and the owner did not
// choose theirs.
func (s *Service) takeHigher(ctx context.Context, r Repo, p *SharePerson, now time.Time) error {
	if p.LinkID == "" || p.OwnerSet || s.linkIsDown(p.LinkID) {
		return nil
	}
	l, err := r.GetMailedLink(ctx, p.LinkID)
	if err != nil || !l.waits(now) || librarydomain.RoleMay(p.Role, l.Role) {
		return err
	}
	p.Role, p.State, p.AcceptedAt = l.Role, librarydomain.ShareIn, now
	return r.PutSharePerson(ctx, *p)
}

// acceptAlways accepts p and whatever else waits from the owner, and all they
// send from now on, as Always accept of a copy does.
func (s *Service) acceptAlways(ctx context.Context, r Repo, rec *recorder, p SharePerson, now time.Time) error {
	if err := r.AddContact(ctx, p.Person, p.Owner, now); err != nil {
		return err
	}
	if err := s.acceptWaiting(ctx, r, rec, p.Person, p.Owner, now); err != nil {
		return err
	}
	return s.eachFrom(ctx, r, p.Person, p.Owner, "", func(o *sharingdomain.Recipient) { o.AcceptRequest(now) })
}

// acceptWaiting accepts every artifact of owner's that waits for person and
// that nothing closes to them. The caller holds both accounts.
func (s *Service) acceptWaiting(ctx context.Context, r Repo, rec *recorder, person, owner kernel.OwnerID, now time.Time) error {
	rows, err := r.ListSharedWith(ctx, owner, person)
	if err != nil {
		return err
	}
	for _, p := range rows {
		if err := s.stillMailed(ctx, r, &p, now); err != nil {
			return err
		}
		if p.State != librarydomain.ShareInvited || !p.open(now) {
			continue
		}
		if err := r.HoldArtifact(ctx, owner, p.ArtifactID); err != nil {
			if kernel.Is(err, kernel.KindNotFound) {
				continue
			}
			return err
		}
		if may, err := r.MayAnswer(ctx, person, p.ArtifactID); err != nil {
			return err
		} else if !may {
			continue
		}
		if err := s.acceptOriginal(ctx, r, rec, p, now); err != nil {
			return err
		}
	}
	return nil
}

// undoDecline makes an invitation the person declined wait again. Nothing else
// is undone: who came in leaves, and a block is lifted in Settings → People.
func (s *Service) undoDecline(ctx context.Context, had SharePerson) (SharedItem, error) {
	now := s.d.Clock.Now()
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		p, err := s.answerable(ctx, r, had)
		if err != nil {
			return err
		}
		if p.State == librarydomain.ShareInvited && p.open(now) {
			return nil // back already: the first answer to Undo was lost
		}
		if p.State != librarydomain.ShareDeclined || p.AcceptedAt.IsZero() || !p.open(now) {
			return missingShare()
		}
		p.State, p.AcceptedAt = librarydomain.ShareInvited, time.Time{}
		if err := r.PutSharePerson(ctx, p); err != nil {
			return err
		}
		return rec.add(ctx, p.Person, sharingdomain.EventShareDecided, "", p.ArtifactID, now)
	})
	if err != nil {
		return SharedItem{}, err
	}
	return s.originalItem(ctx, &had)
}

// Leave takes the caller out of somebody else's artifact. The owner reads it in
// the trace; a new invitation lets them in again, and the link they came by while
// it is open.
func (s *Service) Leave(ctx context.Context, x library.Reach) error {
	if x.Agent() {
		return missingShare()
	}
	if x.Owned() {
		return kernel.Invalid("this artifact is yours").WithFix("delete it instead")
	}
	now := s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		p, err := s.answerable(ctx, r, SharePerson{Owner: x.Owner(), Person: x.Caller(), ArtifactID: x.ArtifactID()})
		if err != nil {
			return err
		}
		if p.State != librarydomain.ShareIn {
			return missingShare()
		}
		if err := r.SetShareState(ctx, p, librarydomain.ShareLeft); err != nil {
			return err
		}
		if err := closeMembership(ctx, r, rec, p, library.ByPerson(p.Person), now); err != nil {
			return err
		}
		line := library.TraceLine{Owner: p.Owner, ArtifactID: p.ArtifactID, By: library.ByPerson(p.Person), Action: librarydomain.TracePersonLeft, RoleFrom: p.Role, At: now}
		if err := library.WriteTrace(ctx, r, line.About(librarydomain.SubjectPerson, string(p.Person))); err != nil {
			return err
		}
		if err := rec.add(ctx, p.Person, sharingdomain.EventShareDecided, "", p.ArtifactID, now); err != nil {
			return err
		}
		return rec.add(ctx, p.Owner, sharingdomain.EventSharingChanged, p.ArtifactID, string(p.Person), now)
	})
}

// claimOriginal is what the link in an email about an artifact does for the
// account with that address: the artifact waits for their answer. Following it
// is no consent. Where they are in already it gives the link's role, if that is
// more and the owner did not choose theirs. Somebody the owner removed or either
// of the two blocked stays out.
func (s *Service) claimOriginal(ctx context.Context, r Repo, rec *recorder, inv *sharingdomain.Invite, person kernel.OwnerID, now time.Time) (*SharePerson, error) {
	link, p, err := s.lockMailed(ctx, r, inv, person)
	if err != nil {
		return nil, err
	}
	if link.UsedBy == person && p.State == librarydomain.ShareIn {
		// Opened again: it may have been down when they accepted.
		if missedHigher(&p, &link) {
			return &p, raise(ctx, r, rec, &p, &link, now)
		}
		return &p, nil
	}
	back := link.leadsBack(person, now)
	if err := claimable(ctx, r, &link, &p, person, now); err != nil {
		return nil, err
	}
	if p.State == librarydomain.ShareIn {
		return &p, raise(ctx, r, rec, &p, &link, now)
	}
	if p.State == librarydomain.ShareInvited && (back || p.LinkID == link.ID) && p.open(now) {
		return &p, nil
	}
	next := askedBy(&link, &p, person, now)
	if err := r.PutSharePerson(ctx, next); err != nil {
		return nil, err
	}
	return &next, rec.add(ctx, person, sharingdomain.EventShareRequested, "", next.ArtifactID, now)
}

// claimable refuses a link that brings person, who stands at p, nothing now. Who
// comes back needs a place; a link that waits has its own already.
func claimable(ctx context.Context, r Repo, link *MailedLink, p *SharePerson, person kernel.OwnerID, now time.Time) error {
	blocked, err := eitherBlocks(ctx, r, person, link.Owner)
	if err != nil {
		return err
	}
	back := link.leadsBack(person, now)
	if blocked || !back && !link.waits(now) || p.State == librarydomain.ShareRemoved {
		return takenBack()
	}
	if !back {
		return nil
	}
	return roomFor(ctx, r, link.Owner, link.ArtifactID, person, now)
}

func takenBack() error {
	return kernel.NotFound("what this invite brought was taken back").WithFix("ask who sent it to share it again")
}

// askedBy is the row of person, who stands at p, once they followed link.
func askedBy(link *MailedLink, p *SharePerson, person kernel.OwnerID, now time.Time) SharePerson {
	next := SharePerson{Owner: link.Owner, ArtifactID: link.ArtifactID, Person: person, Role: link.Role, State: librarydomain.ShareInvited,
		CameBy: CameByEmail, LinkID: link.ID, SentToSealed: link.SentToSealed, EndsAt: link.EndsAt, CreatedAt: now}
	switch {
	case p.open(now) && !link.UsedAt.IsZero(): // a newer invitation, which they declined, counts
		next = *p
		next.State, next.AcceptedAt = librarydomain.ShareInvited, time.Time{}
	case p.open(now) && p.CameBy == CameByHandle: // its line stays as it is (askByMail)
		next.Role, next.CameBy, next.EndsAt, next.CreatedAt = p.Role, p.CameBy, p.EndsAt, p.CreatedAt
	case p.open(now):
		next.Role, next.CreatedAt = higher(p.Role, link.Role), p.CreatedAt
	}
	if p.OwnerSet {
		next.Role, next.OwnerSet = p.Role, true
	}
	return next
}

// lockMailed is the link of an invite, and where person stands with its
// artifact, both read under the locks of a change.
func (s *Service) lockMailed(ctx context.Context, r Repo, inv *sharingdomain.Invite, person kernel.OwnerID) (l MailedLink, p SharePerson, err error) {
	if inv.Sender == person || s.linkIsDown(inv.CopyID) {
		return l, p, takenBack()
	}
	if l, err = r.GetMailedLink(ctx, inv.CopyID); err == nil {
		p, err = s.answerable(ctx, r, SharePerson{Owner: l.Owner, Person: person, ArtifactID: l.ArtifactID})
	}
	if err == nil { // it may have been used or closed meanwhile
		l, err = r.GetMailedLink(ctx, l.ID)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		err = takenBack()
	}
	return l, p, err
}

// raise gives somebody who is in the role of the link that was mailed to them,
// if it lets them do more and the owner did not choose theirs, and uses the
// link up.
func raise(ctx context.Context, r Repo, rec *recorder, p *SharePerson, l *MailedLink, now time.Time) error {
	if p.OwnerSet || librarydomain.RoleMay(p.Role, l.Role) {
		return r.UseMailedLink(ctx, l.ID, p.Person, now)
	}
	from := p.Role
	p.Role, p.LinkID, p.SentToSealed = l.Role, l.ID, l.SentToSealed
	if err := r.PutSharePerson(ctx, *p); err != nil {
		return err
	}
	return joined(ctx, r, rec, *p, from, now)
}

// missedHigher reports whether p accepted their invitation by handle while the
// link that was mailed to them as well was taken down, so that they went without
// its higher role (takeHigher): in time, and nothing about them changed since.
func missedHigher(p *SharePerson, l *MailedLink) bool {
	return p.State == librarydomain.ShareIn && !p.OwnerSet && p.LinkID == l.ID && !l.Closed &&
		l.UsedBy == p.Person && l.UsedAt.Equal(p.AcceptedAt) && l.open(p.AcceptedAt) && !librarydomain.RoleMay(p.Role, l.Role)
}

// raiseRestored gives who used the mailed link l the role they missed while it
// was down, once it isn't any more.
func (s *Service) raiseRestored(ctx context.Context, r Repo, rec *recorder, l *sharingdomain.ShareLink) error {
	if s.linkIsDown(l.ID) {
		return nil
	}
	if err := library.LockBoth(ctx, r, l.Owner, l.UsedBy); err != nil {
		return err
	}
	if err := r.HoldArtifact(ctx, l.Owner, l.ArtifactID); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return nil
		}
		return err
	}
	link, err := r.GetMailedLink(ctx, l.ID)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	p, err := s.personOn(ctx, r, l.ArtifactID, l.UsedBy, now)
	if err != nil || !missedHigher(&p, &link) {
		return err
	}
	return raise(ctx, r, rec, &p, &link, now)
}

// checkOriginalReason refuses a reason the admins would not get, before
// anybody is blocked.
func (s *Service) checkOriginalReason(ctx context.Context, p SharePerson, why string) error {
	if err := checkReason(why); err != nil || strings.TrimSpace(why) == "" {
		return err
	}
	return s.d.Accounts.CheckRoom(ctx, s.originalReport(p, why))
}

// originalReport tells the admins about an account whose invitation somebody
// blocked and reported. The person has not seen the artifact, so the report is
// about the account and shows nothing of it.
func (s *Service) originalReport(p SharePerson, why string) account.NewReport {
	why = strings.TrimSpace(why)
	reason := "Blocked and reported by somebody they invited to an artifact"
	if why != "" {
		reason += ": " + why
	}
	return account.NewReport{Kind: account.ReportAccount, AccountID: p.Owner, TargetRef: string(p.Owner), Title: "An invitation to an artifact",
		Reason: reason, NoWords: why == "", By: p.Person,
		// Two people's reports about one account stay apart.
		Snapshot: "Invited: " + string(p.Person), ShownAt: p.CreatedAt}
}
