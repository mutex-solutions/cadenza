package sharing

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What the owner does later with somebody on an artifact: another role,
// Remove, and taking back an invitation. An address that was invited goes by
// its link's id, never by the account behind it.

// PersonSet changes one person on an artifact: a role, or Removed.
type PersonSet struct {
	Role    string // librarydomain.RoleEdit or RoleView
	Removed bool
	// RenewLink resets the link they used when removing them.
	RenewLink bool
}

// PersonChanged is what became of it.
type PersonChanged struct {
	// With is the person's line, nil once they are removed.
	With *SharedWith
	// Link is the reset link, ready to copy.
	Link *ShareLinkView
}

func (in *PersonSet) check() error {
	if in.Removed == (in.Role != "") {
		return kernel.Invalid("say one thing: a role, or removed")
	}
	if in.RenewLink && !in.Removed {
		return kernel.Invalid("renew_link goes with removed").WithFix("use share-link-renew to reset just the link")
	}
	if in.Removed {
		return nil
	}
	return sharingdomain.CheckShareRole(in.Role)
}

// onArtifact is somebody on an artifact as the owner names them.
type onArtifact struct {
	row SharePerson // the zero row for nobody
	// link is the emailed invitation, when who names its id.
	link *MailedLink
}

// in reports whether they can open the artifact.
func (at *onArtifact) in() bool { return at.row.State == librarydomain.ShareIn }

// SetSharePerson changes the role of somebody on the owner's artifact, or
// removes them. Removing is for good: no link lets them in again, only the
// owner's giving by name. Somebody who isn't there is no error to remove, so
// the answer never tells which account an invited address has.
func (s *Service) SetSharePerson(ctx context.Context, c library.Caller, artifactID, who string, in PersonSet) (PersonChanged, error) {
	x, err := s.d.Artifacts.Resolve(ctx, c, artifactID, librarydomain.RoleOwner)
	if err != nil {
		return PersonChanged{}, err
	}
	if err := in.check(); err != nil {
		return PersonChanged{}, err
	}
	owner := x.Owner()
	v, err := s.viewer(ctx, owner)
	if err != nil {
		return PersonChanged{}, err
	}
	// Read first for whose account to lock, and again under the locks.
	was, err := findOn(ctx, s.d.Store, owner, artifactID, who)
	if err != nil {
		return PersonChanged{}, err
	}
	var at onArtifact
	var renewed *sharingdomain.ShareLink
	now := s.d.Clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := library.LockBoth(ctx, r, owner, orOwner(was.row.Person, owner)); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, owner, artifactID); err != nil {
			return err
		}
		if at, err = findOn(ctx, r, owner, artifactID, who); err != nil {
			return err
		}
		if !in.Removed {
			return s.newRole(ctx, r, rec, &at, in.Role, now)
		}
		if in.RenewLink && at.in() && at.row.CameBy == CameByLink {
			if renewed, err = s.renewBehind(ctx, r, rec, owner, at.row.LinkID); err != nil {
				return err
			}
		}
		return putOut(ctx, r, rec, &at, now)
	})
	if err != nil {
		return PersonChanged{}, err
	}
	return s.personChanged(ctx, &at, renewed, in.Removed, v)
}

func (s *Service) personChanged(ctx context.Context, at *onArtifact, renewed *sharingdomain.ShareLink, removed bool, v *viewer) (PersonChanged, error) {
	switch {
	case renewed != nil:
		l, err := s.addressed(ctx, renewed)
		return PersonChanged{Link: &l}, err
	case removed:
		return PersonChanged{}, nil
	case at.link != nil && !at.in():
		with := s.mailedWith(ctx, at.link)
		return PersonChanged{With: &with}, nil
	}
	with, _, err := s.sharedWith(ctx, s.d.Store, &at.row, v, true)
	return PersonChanged{With: &with}, err
}

func orOwner(person, owner kernel.OwnerID) kernel.OwnerID {
	if person == "" {
		return owner
	}
	return person
}

// findOn finds who the owner names: an account's id, or the id of the link in
// an emailed invitation. An account that was only invited by email is not
// found by its id.
func findOn(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID, who string) (at onArtifact, err error) {
	rows, err := r.ListSharePeople(ctx, owner, artifactID)
	if err != nil {
		return at, err
	}
	is := func(p SharePerson) bool { return p.Person == kernel.OwnerID(who) && !p.mailed() }
	if kernel.HasPrefix(who, sharingdomain.PrefixShareLink) {
		l, err := r.GetMailedLink(ctx, who)
		if kernel.Is(err, kernel.KindNotFound) || err == nil && (l.Owner != owner || l.ArtifactID != artifactID) {
			return at, nil
		}
		if err != nil {
			return at, err
		}
		at.link = &l
		is = func(p SharePerson) bool { return p.LinkID == l.ID }
	}
	if i := slices.IndexFunc(rows, is); i >= 0 {
		at.row = rows[i]
	}
	return at, nil
}

// changeLine is the line of the trace about at: about the person, or for an
// address about its link alone.
func (at *onArtifact) changeLine(action, from, to string, now time.Time) library.TraceLine {
	if at.link != nil && !at.in() {
		return library.TraceLine{Owner: at.link.Owner, ArtifactID: at.link.ArtifactID, By: library.ByPerson(at.link.Owner), Action: action,
			LinkID: at.link.ID, RoleFrom: from, RoleTo: to, At: now}
	}
	l := library.TraceLine{Owner: at.row.Owner, ArtifactID: at.row.ArtifactID, By: library.ByPerson(at.row.Owner), Action: action, RoleFrom: from, RoleTo: to, At: now}
	return l.About(librarydomain.SubjectPerson, string(at.row.Person))
}

// hears reports whether somebody in state notices a change to their row:
// somebody who declined does not.
func hears(state string) bool {
	return state == librarydomain.ShareIn || state == librarydomain.ShareInvited
}

// changed writes l, has the owner's apps read again who is on the artifact and,
// with tell, the person's what they may open.
func changed(ctx context.Context, r Repo, rec *recorder, at *onArtifact, tell bool, l library.TraceLine) error {
	if err := library.WriteTrace(ctx, r, l); err != nil {
		return err
	}
	if tell {
		if err := tellMember(ctx, rec, at.row, l.At); err != nil {
			return err
		}
	}
	// A role change refreshes the list without announcing a join.
	ref := l.SubjectID
	if ref == "" {
		ref = l.LinkID
	} else if l.Action == librarydomain.TraceRoleChanged {
		ref = l.ArtifactID
	}
	return rec.add(ctx, l.Owner, sharingdomain.EventSharingChanged, l.ArtifactID, ref, l.At)
}

// newRole gives at another role, also who is only invited.
func (s *Service) newRole(ctx context.Context, r Repo, rec *recorder, at *onArtifact, role string, now time.Time) error {
	address := at.link != nil && !at.in()
	from, there := at.row.Role, at.row.shownByName(now)
	if address {
		from, there = at.link.Role, at.link.waits(now)
	}
	if !there {
		return kernel.NotFound("this person is not on the artifact any more").WithFix("share it with them again")
	}
	if from == role {
		return nil
	}
	tell := hears(at.row.State)
	if address {
		was := offered(&at.row, at.link, now)
		at.link.Role = role
		if err := r.SetMailedLinkRole(ctx, at.link.ID, role); err != nil {
			return err
		}
		tell = offered(&at.row, at.link, now) != was
	}
	if !address || at.row.mailed() { // the line of a handle has its own role
		at.row.Role, at.row.OwnerSet = role, at.row.OwnerSet || !address
		if err := r.PutSharePerson(ctx, at.row); err != nil {
			return err
		}
	}
	if err := follow(ctx, r, rec, at, role, now); err != nil {
		return err
	}
	return changed(ctx, r, rec, at, tell, at.changeLine(librarydomain.TraceRoleChanged, from, role, now))
}

// follow does what the role just given at brings along: Can edit stops Keep up
// to date, and with Can view what they attached closes.
func follow(ctx context.Context, r Repo, rec *recorder, at *onArtifact, role string, now time.Time) error {
	if role == librarydomain.RoleEdit {
		l := at.changeLine("", "", role, now)
		return pauseSync(ctx, r, rec, l.Owner, l.ArtifactID, now)
	}
	if !at.in() {
		return nil
	}
	return closeAttached(ctx, r, rec, at.row, library.ByPerson(at.row.Owner), now)
}

// putOut removes at from the artifact. What the owner did not see any more, as
// an invitation that ended, gets no line, but no link lets them in either.
func putOut(ctx context.Context, r Repo, rec *recorder, at *onArtifact, now time.Time) error {
	line, state := at.changeLine(librarydomain.TracePersonOut, at.row.Role, "", now), at.row.State
	if at.link != nil && !at.in() {
		return takeBackMailed(ctx, r, rec, at, now)
	}
	if state == "" || state == librarydomain.ShareRemoved {
		return nil
	}
	if err := r.SetShareState(ctx, at.row, librarydomain.ShareRemoved); err != nil {
		return err
	}
	// Agents ask again before they invite somebody the owner removed by name.
	if err := r.WithdrawMention(ctx, at.row.Owner, at.row.Person); err != nil {
		return err
	}
	if at.in() {
		if err := closeMembership(ctx, r, rec, at.row, library.ByPerson(at.row.Owner), now); err != nil {
			return err
		}
	}
	if !at.row.shownByName(now) {
		return nil
	}
	return changed(ctx, r, rec, at, hears(state), line)
}

// takeBackMailed takes an emailed invitation back: its link opens nothing any
// more. Somebody who was invited by their handle too stays invited.
func takeBackMailed(ctx context.Context, r Repo, rec *recorder, at *onArtifact, now time.Time) error {
	waited, was := at.link.waits(now), offered(&at.row, at.link, now)
	if err := r.CloseMailedLink(ctx, at.link.ID, now); err != nil {
		return err
	}
	at.link.Closed = true
	tell := offered(&at.row, at.link, now) != was
	switch {
	case at.row.mailed():
		if err := r.SetShareState(ctx, at.row, librarydomain.ShareRemoved); err != nil {
			return err
		}
	case at.row.open(now):
		at.row.LinkID, at.row.SentToSealed = "", ""
		if err := r.PutSharePerson(ctx, at.row); err != nil {
			return err
		}
	}
	if !waited {
		return nil
	}
	return changed(ctx, r, rec, at, tell, at.changeLine(librarydomain.TracePersonOut, at.link.Role, "", now))
}

// renewBehind resets the link a removed person used. It returns nil when
// it is gone or an admin took it down: that never keeps anybody in.
func (s *Service) renewBehind(ctx context.Context, r Repo, rec *recorder, owner kernel.OwnerID, id string) (*sharingdomain.ShareLink, error) {
	if s.d.Sealer == nil || s.isDown(shareLinkPath+id) {
		return nil, nil
	}
	l, err := ownShareLink(ctx, r, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.newToken(l)
	if err := r.UpdateShareLink(ctx, l); err != nil {
		return nil, err
	}
	return l, s.linkDone(ctx, r, rec, l, librarydomain.Traced(librarydomain.TraceLinkChanged, librarydomain.HowReset))
}
