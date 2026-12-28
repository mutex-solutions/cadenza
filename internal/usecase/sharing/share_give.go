package sharing

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Giving an artifact itself to a person by name. The consent, the blocks and
// the limits are those of a copy (send.go). The owner reads the same whatever
// becomes of it: "invited" until the person is in, also when they said no, take
// nothing from the owner or blocked them, and also for an address nobody has.

// GiveInput is who gets an artifact and what they may do with it.
type GiveInput struct {
	To   string // a @handle or an email
	Role string // librarydomain.RoleEdit or RoleView
	// EndsAt is until when the invitation waits, in Unix milliseconds; 0 for
	// sharingdomain.InviteDays from now. Who came in stays.
	EndsAt int64
	// As is SendInput.As.
	As string
}

// Given is what the owner reads after giving.
type Given struct {
	With SharedWith
	// NoMail says that this server sends no email.
	NoMail bool
}

// giving is one Give after its checks.
type giving struct {
	owner      kernel.OwnerID
	artifactID string
	role       string
	to         target
	byEmail    bool
	as         string
	viewer     *viewer // the owner
	now, ends  time.Time
}

// Give opens the owner's artifact to a person, once they accept. Given again
// with the same role it changes nothing, sends nothing and answers the same.
func (s *Service) Give(ctx context.Context, c library.Caller, artifactID string, in GiveInput) (Given, error) {
	g, err := s.checkGive(ctx, c, artifactID, in)
	if err != nil {
		return Given{}, err
	}
	var out gift
	var mail *account.Mail
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := g.lock(ctx, r); err != nil {
			return err
		}
		give := s.giveHandle
		if g.byEmail {
			give = s.giveEmail
		}
		if out, err = give(ctx, r, rec, g); err != nil {
			return err
		}
		from, err := s.goLive(ctx, r, g.owner, g.as)
		mail = nil
		if err == nil && out.mail {
			mail, err = s.givenMail(ctx, r, from, g, out.token)
		}
		return err
	})
	if err != nil {
		return Given{}, err
	}
	// Behind the answer, for an address without an account too: how long the
	// answer takes says nothing about who is there or what they answered.
	s.mailTo(ctx, delivered{mail: mail})
	return Given{With: out.with, NoMail: s.noMail()}, nil
}

// gift is what giving stored: the owner's line, and whether an email says so,
// with the token of its link ("" for a handle).
type gift struct {
	with  SharedWith
	mail  bool
	token string
}

func (s *Service) checkGive(ctx context.Context, c library.Caller, artifactID string, in GiveInput) (giving, error) {
	// First, so that nobody asks who has an account with an artifact that
	// isn't theirs.
	x, err := s.d.Artifacts.Resolve(ctx, c, artifactID, librarydomain.RoleOwner)
	if err != nil {
		return giving{}, err
	}
	if err := notDown(ctx, s.d.Store, x.Owner(), artifactID); err != nil {
		return giving{}, err
	}
	g := giving{owner: x.Owner(), artifactID: artifactID, role: in.Role, as: in.As, now: s.d.Clock.Now()}
	if !s.publicMode() {
		return giving{}, kernel.Conflict("this server is in Local mode, so it has nobody to share with").
			WithFix("send a copy through a Public source, or switch this server to Public mode")
	}
	if in.Role != librarydomain.RoleView && in.Role != librarydomain.RoleEdit {
		return giving{}, kernel.Invalid("the role is %q or %q, not %q", librarydomain.RoleView, librarydomain.RoleEdit, in.Role)
	}
	if g.ends, err = inviteEnd(in.EndsAt, g.now); err != nil {
		return giving{}, err
	}
	to := strings.TrimSpace(in.To)
	if to == "" {
		return giving{}, kernel.Invalid("say who to share it with").WithFix("give an email or a @handle")
	}
	if _, err := s.keep(ctx, g.owner, ""); err != nil {
		return giving{}, err
	}
	if g.viewer, err = s.viewer(ctx, g.owner); err != nil {
		return giving{}, err
	}
	g.byEmail = sharingdomain.ByEmail(to)
	if g.to, err = s.findPerson(ctx, g.owner, to); err != nil {
		return giving{}, err
	}
	if g.to.person.Owner == g.owner {
		return giving{}, kernel.Invalid("that's you").WithFix("choose somebody else")
	}
	return g, s.canReceive(to, g.to)
}

// inviteEnd is until when an invitation waits.
func inviteEnd(ms int64, now time.Time) (time.Time, error) {
	if ms == 0 {
		return now.Add(sharingdomain.InviteTTL), nil
	}
	end := time.UnixMilli(ms).UTC()
	if !end.After(now) || end.After(now.Add(sharingdomain.MaxInviteTTL)) {
		return time.Time{}, kernel.Invalid("an invitation ends between now and %d days from now", int(sharingdomain.MaxInviteTTL.Hours()/24)).
			WithFix("choose another end, or leave it out for %d days", sharingdomain.InviteDays)
	}
	return end, nil
}

// lock takes the accounts, the lower id first, then the artifact, and asks
// again whether an admin closed it.
func (g *giving) lock(ctx context.Context, r Repo) error {
	var err error
	if person := g.to.person.Owner; person != "" {
		err = library.LockBoth(ctx, r, g.owner, person)
	} else {
		err = r.LockOwner(ctx, g.owner)
	}
	if err != nil {
		return err
	}
	if err := r.HoldArtifact(ctx, g.owner, g.artifactID); err != nil {
		return err
	}
	return notDown(ctx, r, g.owner, g.artifactID)
}

// giveHandle gives to an account by its handle.
func (s *Service) giveHandle(ctx context.Context, r Repo, rec *recorder, g giving) (gift, error) {
	person := g.to.person.Owner
	if err := r.ClearOwnerPrompt(ctx, g.owner, g.artifactID, g.to.person.Handle); err != nil {
		return gift{}, err
	}
	if blocked, err := r.IsBlocked(ctx, g.owner, person); err != nil {
		return gift{}, err
	} else if blocked {
		return gift{}, kernel.Conflict("you blocked this person").WithFix("unblock them in Settings → People first")
	}
	had, err := s.personOn(ctx, r, g.artifactID, person, g.now)
	if err != nil {
		return gift{}, err
	}
	if had.shownByName(g.now) {
		return s.givenBefore(ctx, r, &had, g)
	}
	if err := s.room(ctx, r, g); err != nil {
		return gift{}, err
	}
	line := g.line(librarydomain.TracePersonInvited).About(librarydomain.SubjectPerson, string(person))
	if err := s.gave(ctx, r, rec, g, line); err != nil {
		return gift{}, err
	}
	p := g.row(CameByHandle)
	if had.open(g.now) {
		// They have an invitation by email, which the owner sees as an address:
		// it stays, and one answer is for both.
		// Its role is not shown here: it would tell whose address that is.
		p.LinkID, p.SentToSealed = had.LinkID, had.SentToSealed
	}
	shown, err := s.ask(ctx, r, rec, &p, had, g)
	if err != nil {
		return gift{}, err
	}
	with, _, err := s.sharedWith(ctx, r, &p, g.viewer, true)
	repeat := had.open(g.now) && had.Role == g.role
	return gift{with: with, mail: shown && !repeat && !had.CreatedAt.After(g.now.Add(-mailAgain))}, err
}

// mailAgain is how long somebody who was removed and invited again gets no
// second email.
const mailAgain = time.Hour

// ask stores p as the person's consent leaves it: invited, in at once because
// they always accept from the owner (by their handle only), or declined without a word because they
// take nothing from them or said no before. shown is whether they see it.
func (s *Service) ask(ctx context.Context, r Repo, rec *recorder, p *SharePerson, had SharePerson, g giving) (shown bool, err error) {
	contact, blocked, err := r.Standing(ctx, p.Person, p.Owner)
	if err != nil {
		return false, err
	}
	if !blocked {
		if blocked, err = r.IsBlocked(ctx, p.Owner, p.Person); err != nil {
			return false, err
		}
	}
	d := sharingdomain.Deliver(g.to.person, contact, blocked || s.suspended(p.Person))
	if d == sharingdomain.Accept && (g.to.person.Handle == "" || g.byEmail) {
		// Without a handle the others would see somebody without a name: accepting
		// gives them one. By an address, being in at once would tell whose it is.
		d = sharingdomain.AsRequest
	}
	switch {
	case d == sharingdomain.Drop:
		p.State = librarydomain.ShareDeclined
	case d == sharingdomain.Accept:
		p.State, p.AcceptedAt = librarydomain.ShareIn, g.now
	case had.saidNo():
		p.State, p.AcceptedAt = librarydomain.ShareDeclined, had.AcceptedAt
	default:
		p.State = librarydomain.ShareInvited
	}
	if err := r.PutSharePerson(ctx, *p); err != nil {
		return false, err
	}
	switch p.State {
	case librarydomain.ShareIn:
		return true, joined(ctx, r, rec, *p, "", g.now)
	case librarydomain.ShareInvited:
		return true, rec.add(ctx, p.Person, sharingdomain.EventShareRequested, "", p.ArtifactID, g.now)
	}
	return false, nil
}

// gave is what giving does whoever it reaches: Keep up to date stops for who
// may edit, also while they are only invited, the trace has its line, and the
// owner's apps read the list again.
func (s *Service) gave(ctx context.Context, r Repo, rec *recorder, g giving, line library.TraceLine) error {
	if g.role == librarydomain.RoleEdit {
		if err := pauseSync(ctx, r, rec, g.owner, g.artifactID, g.now); err != nil {
			return err
		}
	}
	if err := library.WriteTrace(ctx, r, line); err != nil {
		return err
	}
	if line.Action == librarydomain.TraceMentionShared && line.By.Kind == librarydomain.ActorAgent {
		return rec.add(ctx, g.owner, sharingdomain.EventSharingChanged, g.artifactID, mentionSharedRef+line.SubjectID, g.now)
	}
	// Named for the artifact, not the person: it notifies nobody.
	return rec.add(ctx, g.owner, sharingdomain.EventSharingChanged, g.artifactID, g.artifactID, g.now)
}

// joined records that p came in: its line, the link they used, and an event
// for both.
func joined(ctx context.Context, r Repo, rec *recorder, p SharePerson, roleFrom string, now time.Time) error {
	if p.LinkID != "" {
		if err := r.UseMailedLink(ctx, p.LinkID, p.Person, now); err != nil {
			return err
		}
	}
	line := library.TraceLine{Owner: p.Owner, ArtifactID: p.ArtifactID, By: library.ByPerson(p.Person), Action: librarydomain.TracePersonJoined,
		LinkID: p.LinkID, RoleFrom: roleFrom, RoleTo: p.Role, At: now}
	line = line.About(librarydomain.SubjectPerson, string(p.Person))
	if roleFrom != "" {
		// An existing member opened a mailed link with a higher role.
		line.Action = librarydomain.TraceRoleChanged
		return changed(ctx, r, rec, &onArtifact{row: p}, true, line)
	}
	if err := library.WriteTrace(ctx, r, line); err != nil {
		return err
	}
	if err := rec.add(ctx, p.Person, sharingdomain.EventSharedChanged, p.ArtifactID, p.ArtifactID, now); err != nil {
		return err
	}
	return rec.add(ctx, p.Owner, sharingdomain.EventSharingChanged, p.ArtifactID, string(p.Person), now)
}

// room refuses one more person on the artifact, or in this hour. It counts
// what the owner sees, so it says nothing about who answered.
func (s *Service) room(ctx context.Context, r Repo, g giving) error {
	n, err := places(ctx, r, g.owner, g.artifactID, "", g.now)
	if err != nil {
		return err
	}
	if n >= sharingdomain.MaxPeople {
		return kernel.Invalid("an artifact can be shared with %d people", sharingdomain.MaxPeople).WithReason(kernel.ReasonTooMany).
			WithFix("remove somebody first")
	}
	return s.checkHour(ctx, r, g.owner, g.now)
}

// places counts who is in an artifact or may still come in by name, without
// person: each once, and an address with nobody behind it too.
func places(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string, person kernel.OwnerID, now time.Time) (int, error) {
	rows, err := r.ListSharePeople(ctx, owner, artifactID)
	if err != nil {
		return 0, err
	}
	links, err := r.ListMailedLinks(ctx, owner, artifactID)
	if err != nil {
		return 0, err
	}
	n, theirs := 0, ""
	for i := range rows {
		if rows[i].Person == person {
			theirs = rows[i].LinkID
		} else if rows[i].shownByName(now) {
			n++
		}
	}
	for i := range links {
		if links[i].waits(now) && links[i].ID != theirs {
			n++
		}
	}
	return n, nil
}

// givenBefore answers for somebody the owner already sees on the artifact.
func (s *Service) givenBefore(ctx context.Context, r Repo, had *SharePerson, g giving) (gift, error) {
	if err := sameRole(had.Role, g.role); err != nil {
		return gift{}, err
	}
	with, _, err := s.sharedWith(ctx, r, had, g.viewer, true)
	return gift{with: with}, err
}

func sameRole(has, want string) error {
	if has == want {
		return nil
	}
	return kernel.Conflict("this is shared with them already, with another role").WithFix("change what they may do in the list of people")
}

// higher is the role of the two that may do more.
func higher(a, b string) string {
	if librarydomain.RoleMay(a, b) {
		return a
	}
	return b
}

// row is a new row for g's person.
func (g *giving) row(by string) SharePerson {
	return SharePerson{Owner: g.owner, ArtifactID: g.artifactID, Person: g.to.person.Owner, Role: g.role, CameBy: by, EndsAt: g.ends, CreatedAt: g.now}
}

func (g *giving) line(action string) library.TraceLine {
	return library.TraceLine{Owner: g.owner, ArtifactID: g.artifactID, By: library.ByPerson(g.owner), Action: action, RoleTo: g.role, At: g.now}
}

// personOn is where person stands with the artifact now, the zero SharePerson
// for nowhere.
func (s *Service) personOn(ctx context.Context, r Repo, artifactID string, person kernel.OwnerID, now time.Time) (SharePerson, error) {
	if person == "" {
		return SharePerson{}, nil
	}
	p, err := r.GetSharePerson(ctx, artifactID, person)
	if kernel.Is(err, kernel.KindNotFound) {
		return SharePerson{}, nil
	}
	if err != nil {
		return p, err
	}
	err = s.stillMailed(ctx, r, &p, now)
	return p, err
}

// linkIsDown reports whether an admin took down the link with this id. A mailed
// one that is down brings nothing, as if it were deleted, until it is restored.
func (s *Service) linkIsDown(id string) bool { return id != "" && s.isDown(shareLinkPath+id) }

// longOver is an end that has passed whenever somebody compares it with the
// time: a caller may have read the clock before the row.
var longOver = time.UnixMilli(1).UTC()

// stillMailed makes p, an invitation by handle that ended, the one in the email
// they got as well, while that waits: each of the two has its own role and end.
// A role the owner chose stays. An invitation by email whose link an admin took
// down is over.
func (s *Service) stillMailed(ctx context.Context, r Repo, p *SharePerson, now time.Time) error {
	asked := p.State == librarydomain.ShareInvited || p.State == librarydomain.ShareDeclined
	if asked && s.linkIsDown(p.LinkID) {
		if p.mailed() && p.open(now) {
			p.EndsAt = longOver
		}
		return nil
	}
	if !asked || p.CameBy != CameByHandle || p.LinkID == "" || p.open(now) {
		return nil
	}
	l, err := r.GetMailedLink(ctx, p.LinkID)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && !l.waits(now) {
		return nil
	}
	if err != nil {
		return err
	}
	p.CameBy, p.EndsAt = CameByEmail, l.EndsAt
	if !p.OwnerSet {
		p.Role = l.Role
	}
	return nil
}

// offered is the role p is asked to accept with now, "" while nothing waits for
// them: that of their row, or of l, the invitation mailed to them, when it
// gives more. The list of what is shared with them says the same
// (SharedOriginalsSQL).
func offered(p *SharePerson, l *MailedLink, now time.Time) string {
	if p.State != librarydomain.ShareInvited {
		return ""
	}
	role := ""
	if p.open(now) && !p.mailed() {
		role = p.Role
	}
	switch {
	case !l.waits(now) || role != "" && p.OwnerSet:
		return role
	case role == "":
		return l.Role
	}
	return higher(l.Role, role)
}

// open reports whether an invitation runs, also one the person said no to.
func (p *SharePerson) open(now time.Time) bool {
	return (p.State == librarydomain.ShareInvited || p.State == librarydomain.ShareDeclined) && (p.EndsAt.IsZero() || now.Before(p.EndsAt))
}

// saidNo reports whether the person declined. Removing them and giving it again
// doesn't ask a second time.
func (p *SharePerson) saidNo() bool {
	return (p.State == librarydomain.ShareDeclined || p.State == librarydomain.ShareRemoved) && !p.AcceptedAt.IsZero()
}

// mailed reports whether the owner sees the row as the address an email went
// to: who has that address shows only once they are in.
func (p *SharePerson) mailed() bool {
	return p.State != librarydomain.ShareIn && p.CameBy == CameByEmail && p.LinkID != ""
}

// shownByName reports whether the owner's list has a line for the row.
func (p *SharePerson) shownByName(now time.Time) bool {
	return p.State == librarydomain.ShareIn || p.open(now) && !p.mailed()
}

// givenMail is the email about an artifact, nil when none goes out. With a
// token it opens only for the account with the address it is sent to. It has no
// title, as every email about something shared.
func (s *Service) givenMail(ctx context.Context, r Repo, from sharingdomain.Profile, g giving, token string) (*account.Mail, error) {
	if g.to.email == "" || g.to.stopped {
		return nil, nil
	}
	may := "You can view it after you accept."
	if g.role == librarydomain.RoleEdit {
		may = "You can view and edit it after you accept."
	}
	if token != "" {
		sign, first := "Sign in or sign up", ""
		if !g.to.canJoin {
			sign, first = "Sign in", accountFirst
		}
		return s.sharedMail(from, nil, g.to.email, may+"\n\n"+sign+" with this email to see it: "+s.d.BaseURL+"/invites/"+token+"\n\n"+first+
			"The invitation expires on "+g.ends.UTC().Format("2 January 2006 UTC")+".\n\nStop all invites to this address: "+
			s.d.BaseURL+"/invites/stop?token="+token+"\n"), nil
	}
	stop, token := sharingdomain.NewStopLink(g.owner, g.to.email, g.artifactID, g.now)
	if err := r.CreateShareInvite(ctx, stop); err != nil {
		return nil, err
	}
	return s.sharedMail(from, nil, g.to.email, may+"\n\nOpen Shared with you: "+s.d.WebURL()+"/shared\n\nYou choose who can send to you in Settings → People.\n\n"+
		"Don't want these emails? Stop them and all invitations to this email: "+s.d.BaseURL+"/invites/stop?token="+token+"\n"), nil
}
