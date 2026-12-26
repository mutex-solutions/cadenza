package sharing

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// sending is one send to a person, with an optional stable sent-copy id for
// an owner-approved request that may be retried.
type sending struct {
	owner      kernel.OwnerID
	artifactID string
	snap       library.Snapshot
	in         SendInput
	sentBy     string
	machineID  string
	sentID     string
}

// Send sends a frozen copy to a person by @handle or email: here, or
// through a share host where they have an account.
func (s *Service) Send(ctx context.Context, owner kernel.OwnerID, artifactID string, in SendInput) (SentCopy, error) {
	snap, err := s.d.Artifacts.Snapshot(ctx, owner, artifactID, in.Version)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.checkSyncVersion(ctx, owner, artifactID, in.Version, in.Sync); err != nil {
		return SentCopy{}, err
	}
	return s.send(ctx, sending{owner: owner, artifactID: artifactID, snap: snap, in: in})
}

func (s *Service) send(ctx context.Context, m sending) (SentCopy, error) {
	to := strings.TrimSpace(m.in.To)
	if to == "" {
		return SentCopy{}, kernel.Invalid("say who to send it to").WithFix("give an email or a @handle")
	}
	if err := s.chooseHost(ctx, &m); err != nil {
		return SentCopy{}, err
	}
	// One at a time for an address: a second send at the same moment would
	// pass the check for a copy the first has not recorded yet.
	release, err := s.claimCopy(&sharingdomain.Sent{Owner: m.owner, ArtifactID: m.artifactID, HostID: m.in.HostID,
		Audience: sharingdomain.AudiencePerson, To: to})
	if err != nil {
		return SentCopy{}, err
	}
	defer release()
	if m.in.SendID != "" {
		if first, err := s.sentBefore(ctx, &m); err != nil || first != nil {
			return s.wireOf(ctx, first, err)
		}
	}
	return s.sendNew(ctx, m, to)
}

// sendNew sends a copy that no earlier call of the same send made. The
// caller holds the claim on the address.
func (s *Service) sendNew(ctx context.Context, m sending, to string) (SentCopy, error) {
	if m.in.HostID != "" {
		return s.sendRemote(ctx, m)
	}
	if _, err := s.keep(ctx, m.owner, ""); err != nil {
		return SentCopy{}, err
	}
	target, err := s.findPerson(ctx, m.owner, to)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.canReceive(to, target); err != nil {
		return SentCopy{}, err
	}
	now := s.d.Clock.Now()
	sent := m.toPerson(to, now)
	var d delivered
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		c, err := NewCopy(m.owner, sharingdomain.AudiencePerson, s.safe(contentOf(m.snap)), s.incoming("", "", m.artifactID, m.snap).Origin, now)
		if err != nil {
			return err
		}
		// The account, the artifact, then the copy's files: the order every
		// change to an artifact takes them, and an account deletion too.
		if err := r.LockOwner(ctx, m.owner); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, m.owner, m.artifactID); err != nil {
			return err
		}
		// Under the locks, so of two sends at once the second sees the first.
		// A handle and an email of one person are two addresses: refusing the
		// second would tell the sender whose they are, so the person gets a
		// second copy and sees one (onecopy.go).
		if err := notSentYet(ctx, r, m, sameAddress(to, target.person.Owner)); err != nil {
			return err
		}
		if d, err = s.deliver(ctx, r, rec, c, target, m.in.As); err != nil {
			return err
		}
		sent.CopyID, sent.Recipient, sent.Link = c.ID, d.person, s.link(ctx, c)
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, m.owner, sharingdomain.EventCopyChanged, m.artifactID, sent.ID, now)
	})
	if err != nil {
		return SentCopy{}, err
	}
	s.mailTo(ctx, d)
	out, err := s.sentWire(ctx, sent, "")
	out.NoMail = s.noMail()
	return out, err
}

// sameAddress picks the copies sent to the address to, which is person here;
// by handle, whatever the person's handle was then. An email is only compared
// as text.
func sameAddress(to string, person kernel.OwnerID) func(*sharingdomain.Sent) bool {
	return func(x *sharingdomain.Sent) bool {
		if sharingdomain.ByEmail(to) || sharingdomain.ByEmail(x.To) {
			return sharingdomain.Address(x.To) == sharingdomain.Address(to)
		}
		return x.Recipient == person
	}
}

// toPerson is the record of a copy sent to a person here, under the id of
// the copy it finishes when there is one.
func (m sending) toPerson(to string, now time.Time) *sharingdomain.Sent {
	sent := sharingdomain.NewSent(original(m.owner, m.artifactID, m.snap), sharingdomain.AudiencePerson, m.in.Sync, now)
	if m.sentID != "" {
		sent.ID = m.sentID
	}
	sent.To, sent.SentBy, sent.MachineID, sent.SyncSet = to, m.sentBy, m.machineID, true
	return sent
}

// chooseHost names the source of a send that names none.
func (s *Service) chooseHost(ctx context.Context, m *sending) error {
	if m.in.HostID != "" {
		return nil
	}
	through, err := s.sendsThrough(ctx, m.owner)
	m.in.HostID = through
	return err
}

// canReceive refuses a suspended member here, by handle: an email is answered
// as one without an account is.
func (s *Service) canReceive(to string, t target) error {
	if p := t.person.Owner; p != "" && !t.byEmail && s.suspended(p) {
		return kernel.Forbidden("%s can't receive copies on %s right now", to, s.server()).
			WithFix("send to someone else, or ask the server's admins")
	}
	return nil
}

// errHasCopy marks the refusal of a second copy for one address.
var errHasCopy = errors.New("one copy for each address")

// notSentYet refuses a second copy of one artifact for the same address:
// it has one copy, which the sender updates or removes. A retried
// owner-approved request finds its own record and goes on, and a copy that
// was never confirmed is sent again.
func notSentYet(ctx context.Context, copies CopyRepo, m sending, same func(*sharingdomain.Sent) bool) error {
	sent, err := copies.ListActiveSent(ctx, m.owner, m.artifactID)
	if err != nil {
		return err
	}
	for i := range sent {
		x := &sent[i]
		if x.Audience != sharingdomain.AudiencePerson || x.ID == m.sentID || x.Unfinished() || x.HostID != m.in.HostID || !same(x) {
			continue
		}
		has := kernel.Conflict("%s already has a copy of this", strings.TrimSpace(m.in.To)).
			WithFix("update their copy in the list, or remove it and send again")
		has.Err = errHasCopy
		return has
	}
	return nil
}

// fixSource is what the owner of a Local server does before a send can go out.
const fixSource = "connect a Public source in Settings → Sharing, then send again"

// sendsThrough is the source a send goes through when none was named, "" for
// this server. A Local server has no people of its own, so there it is the
// one connected source; with none or several the send is refused.
func (s *Service) sendsThrough(ctx context.Context, owner kernel.OwnerID) (string, error) {
	if s.publicMode() {
		return "", nil
	}
	hosts, err := s.hosts(ctx, owner)
	if err != nil {
		return "", err
	}
	hosts = slices.DeleteFunc(hosts, func(h sharingdomain.Host) bool {
		return s.isHere(h.URL) || s.refused.has(h.Key) || s.checkHosted(h.URL) != nil
	})
	switch len(hosts) {
	case 0:
		return "", kernel.Conflict("this server is in Local mode, so it has nobody to send to").
			WithFix(fixSource)
	case 1:
		return hosts[0].ID, nil
	}
	return "", kernel.Invalid("several sources can send this: say which one").
		WithFix("add --host with one of: %s", strings.Join(hostChoices(hosts), ", "))
}

// hostChoices names hosts so that each choice means one of them: by id where
// two share a name.
func hostChoices(hosts []sharingdomain.Host) []string {
	named := map[string]int{}
	for _, h := range hosts {
		named[strings.ToLower(h.Name)]++
	}
	out := make([]string, len(hosts))
	for i, h := range hosts {
		if out[i] = strconv.Quote(h.Name); named[strings.ToLower(h.Name)] > 1 {
			out[i] = h.ID
		}
	}
	return out
}

// sendRemote sends through a share host: the host applies the person's
// consent, and answers only "sent" to a handle or "invited" to an email.
func (s *Service) sendRemote(ctx context.Context, m sending) (SentCopy, error) {
	h, err := s.host(ctx, s.d.Store, m.owner, m.in.HostID)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return SentCopy{}, err
	}
	// Nothing locks the host: send lets one at a time go to an address there.
	address := sharingdomain.Address(m.in.To)
	if err := notSentYet(ctx, s.d.Store, m, func(x *sharingdomain.Sent) bool {
		return sharingdomain.Address(x.To) == address
	}); err != nil {
		return SentCopy{}, err
	}
	latest, err := s.latestVersion(ctx, m.owner, m.artifactID, m.snap.Version)
	if err != nil {
		return SentCopy{}, err
	}
	keepsIDs, err := s.pushFiles(ctx, m.owner, Conn{URL: h.URL, Key: h.Key}, m.snap.Files)
	if err != nil {
		return SentCopy{}, err
	}
	sent := sharingdomain.NewSent(original(m.owner, m.artifactID, m.snap), sharingdomain.AudiencePerson, m.in.Sync, s.d.Clock.Now())
	if m.sentID != "" {
		sent.ID = m.sentID
	}
	sent.HostID, sent.To = h.ID, m.in.To
	sent.SentBy, sent.MachineID, sent.SyncSet = m.sentBy, m.machineID, true
	in := s.incoming(sharingdomain.AudiencePerson, m.in.To, m.artifactID, m.snap)
	in.As = m.in.As
	out, err := s.createOn(ctx, h, sent, in, keepsIDs, false)
	if err != nil {
		return SentCopy{}, err
	}
	view := sentView(sent, h.Name, latest, sharingdomain.Seen{})
	view.NoMail = out.NoMail
	return view, nil
}

// delivered is where a person copy went, an account here or an invite, and
// the email about it.
type delivered struct {
	person kernel.OwnerID
	mail   *account.Mail
}

// news is what a delivery gives an email to say: the token of an invite, or
// that an account sees something new.
type news struct {
	token string
	shown bool
}

// deliveredTo is where c went, with the email about it from from.
func (s *Service) deliveredTo(ctx context.Context, r Repo, from sharingdomain.Profile, c *Copy, to target, n news) (d delivered, err error) {
	d.person = to.person.Owner
	switch {
	case n.token != "":
		d.mail = s.inviteMail(ctx, from, c, to.email, n.token)
	case n.shown:
		d.mail, err = s.notice(ctx, r, from, c, to)
	}
	return d, err
}

// deliver stores a copy for a person (an account here, or an invite) and
// applies their consent. A sender with no live handle gets one: as (goLive).
// A blocked sender's copy is stored but never shown, so the sender can't tell.
func (s *Service) deliver(ctx context.Context, r Repo, rec *recorder, c *Copy, to target, as string) (delivered, error) {
	now := s.d.Clock.Now()
	if err := r.LockOwner(ctx, c.Owner); err != nil {
		return delivered{}, err
	}
	n, err := sentThisHour(ctx, r, c.Owner, now)
	if err != nil {
		return delivered{}, err
	}
	if n >= sharingdomain.SendsPerHour {
		return delivered{}, kernel.Forbidden("you sent %d copies to people in the last hour, the most allowed", sharingdomain.SendsPerHour).
			WithFix("wait an hour and send again")
	}
	p := to.person
	if p.Owner == c.Owner {
		return delivered{}, kernel.Invalid("that's you").WithFix("save a copy for yourself instead")
	}
	if err := keepFiles(ctx, r, c); err != nil {
		return delivered{}, err
	}
	if err := r.CreateCopy(ctx, c); err != nil {
		return delivered{}, err
	}
	token, shown := "", false
	if to.byEmail {
		if token, err = s.invite(ctx, r, c, to); err != nil {
			return delivered{}, err
		}
	}
	if p.Owner != "" {
		if shown, err = s.reach(ctx, r, rec, c, p, now); err != nil {
			return delivered{}, err
		}
	}
	from, err := s.goLive(ctx, r, c.Owner, as)
	if err != nil {
		return delivered{}, err
	}
	return s.deliveredTo(ctx, r, from, c, to, news{token: token, shown: shown})
}

// reach delivers c to p as p's consent says. The caller holds the sender's
// lock (LockOwner), which every answer to a sender's copies takes too, so an
// answer and a copy that arrives with it can't miss each other. shown is
// whether p sees something new.
func (s *Service) reach(ctx context.Context, r Repo, rec *recorder, c *Copy, p sharingdomain.Profile, now time.Time) (shown bool, err error) {
	contact, blocked, err := standing(ctx, r, p.Owner, c.Owner)
	if err != nil {
		return false, err
	}
	d := sharingdomain.Deliver(p, contact, blocked)
	rc := sharingdomain.NewRecipient(c.ID, p.Owner, d, blocked, now)
	rc.Delivered = contact
	if err := answerAsBefore(ctx, r, c, rc, now); err != nil {
		return false, err
	}
	if err := r.CreateRecipient(ctx, rc); err != nil {
		return false, err
	}
	has, err := hasVersion(ctx, r, p.Owner, c)
	if err != nil {
		return false, err
	}
	if has && d == sharingdomain.Accept {
		return false, nil
	}
	return rc.Visible() && !has, tellArrived(ctx, rec, c, rc, d, now)
}

// standing is whether person always accepts from sender, and whether they
// blocked them.
func standing(ctx context.Context, r Repo, person, sender kernel.OwnerID) (contact, blocked bool, err error) {
	if contact, err = r.IsContact(ctx, person, sender); err != nil {
		return false, false, err
	}
	blocked, err = r.IsBlocked(ctx, person, sender)
	return contact, blocked, err
}

// tellArrived tells the apps of rc's person what just arrived, if they see it.
func tellArrived(ctx context.Context, rec *recorder, c *Copy, rc *sharingdomain.Recipient, d sharingdomain.Delivery, now time.Time) error {
	switch {
	case d == sharingdomain.Accept:
		return rec.add(ctx, rc.Person, eventlogdomain.EventCopyShared, c.Origin.ArtifactID, c.ID, now)
	case rc.Visible():
		return rec.add(ctx, rc.Person, sharingdomain.EventShareRequested, "", c.ID, now)
	}
	return nil
}

// target is who a copy goes to, found before its transaction: an account
// here, or an email address with no account (an invite), with whether that
// address stopped all invites. An account's email is its confirmed address,
// "" without one; it never reaches the sender.
type target struct {
	person  sharingdomain.Profile
	email   string
	byEmail bool // the sender gave the address, not a handle
	stopped bool
}

// findPerson resolves @handle or email to an account here. Only a verified
// email matches an account: a pending address is treated as unclaimed and
// gets an invite, never a copy delivered to someone else's account. The
// account context is read here, outside the transaction that stores the copy.
// A sender who names handles nobody has too often has to wait, also for one
// somebody has, or it would still tell which exist; an email still works.
func (s *Service) findPerson(ctx context.Context, sender kernel.OwnerID, to string) (target, error) {
	if !sharingdomain.ByEmail(to) {
		if err := s.nobody.take(sender); err != nil {
			return target{}, err.WithReason(kernel.ReasonNobodyTooOften)
		}
		h := strings.TrimPrefix(to, "@")
		p, err := s.d.Store.ProfileByHandle(ctx, strings.ToLower(h))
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

func (s *Service) withMail(ctx context.Context, t target) (target, error) {
	if t.email == "" {
		return t, nil
	}
	var err error
	t.stopped, err = s.d.Accounts.InvitesStopped(ctx, t.email)
	return t, err
}

// seen is what the sender may learn of a person copy held here.
func (s *Service) seen(ctx context.Context, sent *sharingdomain.Sent) (sharingdomain.Seen, error) {
	if sent.CopyID == "" || sent.Removed() {
		return sharingdomain.Seen{}, nil
	}
	person := sent.Recipient
	if person == "" {
		// To an email without an account then: whoever collected it since.
		rcs, err := s.d.Store.ListRecipients(ctx, sent.CopyID)
		if err != nil || len(rcs) == 0 {
			return sharingdomain.Seen{}, err
		}
		person = rcs[0].Person
	}
	rc, err := s.d.Store.GetRecipient(ctx, sent.CopyID, person)
	if err != nil {
		return sharingdomain.Seen{}, err
	}
	return sharingdomain.Seen{Opened: !rc.OpenedAt.IsZero(), Pending: !rc.Delivered}, nil
}

// TakeBackFrom takes back everything you sent one person here by handle:
// what their page lists.
func (s *Service) TakeBackFrom(ctx context.Context, owner kernel.OwnerID, person string) error {
	sent, err := s.sentByHandle(ctx, owner, kernel.OwnerID(person))
	if err != nil {
		return err
	}
	for i := range sent {
		if err := s.remove(ctx, &sent[i]); err != nil {
			return err
		}
	}
	return nil
}
