package sharing

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A copy by link, on the server that holds it. The link is a door and not the
// copy's address: who accepts at the door gets a row of their own and the
// copy's lasting address. Closing the door, its end or a new link stops who
// comes next, never who is in.

// Door is the link of a copy for whoever accepts it. The database has the
// token's fingerprint, to find the copy by, and the token sealed, to show the
// sender the link again.
type Door struct {
	OnePerson bool
	TokenHash string
	Sealed    string
	// UsedBy and UsedAt are who accepted a link for one person, and when.
	UsedBy kernel.OwnerID
	UsedAt time.Time
}

// readersPage is how many readers one answer of copy-status has.
const readersPage = 100

func (s *Service) requireSealer() error {
	if s.d.Sealer == nil {
		return kernel.Conflict("this server can't hold copies by link")
	}
	return nil
}

// newDoor gives c a link nobody has used.
func (s *Service) newDoor(c *Copy) {
	token := newSlug()
	c.Door.TokenHash, c.Door.Sealed = kernel.HashSecret(token), s.d.Sealer.Seal(token, c.ID)
	c.Door.UsedBy, c.Door.UsedAt = "", time.Time{}
}

// address is what the sender hands out: the link of a copy by link, the page
// of any other.
func (s *Service) address(ctx context.Context, c *Copy) (string, error) {
	if c.Audience != sharingdomain.AudienceLink {
		return s.link(ctx, c), nil
	}
	if err := s.requireSealer(); err != nil {
		return "", err
	}
	token, err := s.d.Sealer.Open(c.Door.Sealed, c.ID)
	if err != nil {
		// The key is another one, as after an import into another server.
		s.log.ErrorContext(ctx, "the link of a copy can't be read", "copy", c.ID, "error", err)
		return "", kernel.Conflict("this server can't show the link of this copy any more; it still works").WithFix("reset the copy link")
	}
	return s.base(ctx) + "/s/" + token, nil
}

// renewAddress gives c a new link in place of old, if that is the one it has;
// "" asks for none.
func (s *Service) renewAddress(ctx context.Context, r Repo, c *Copy, old string) error {
	if old == "" {
		return nil
	}
	slug, isLink := slugIn(old), c.Audience == sharingdomain.AudienceLink
	hash := c.Door.TokenHash
	if isLink && kernel.HashSecret(slug) != hash || !isLink && slug != c.Slug {
		return nil
	}
	if err := s.checkMoves(c); err != nil {
		return err
	}
	if !isLink {
		// A report is of the page, so it moves along: its owner still can't
		// decide it, and a takedown takes down the page.
		from := c.path()
		c.Slug = newSlug()
		return r.MoveReports(ctx, from, c.path())
	}
	if err := s.requireSealer(); err != nil {
		return err
	}
	s.newDoor(c)
	return r.RenewDoor(ctx, c, hash)
}

func noSuchPage() error { return kernel.NotFound("no such page") }

// byDoor is the copy a link leads to, open or not.
func (s *Service) byDoor(ctx context.Context, r Repo, token string) (*Copy, error) {
	if token == "" || len(token) > kernel.MaxIDBytes || !s.publicMode() {
		return nil, noSuchPage()
	}
	c, err := r.GetCopyByToken(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) ||
		err == nil && (c.Audience != sharingdomain.AudienceLink || c.Removed() || s.suspended(c.Owner) || s.TakenDown(c)) {
		return nil, noSuchPage()
	}
	return c, err
}

// admits is whether viewer may accept c at its link now, or has: rc is their
// row then. Who was taken out, or is blocked, finds nothing there.
func (s *Service) admits(ctx context.Context, r Repo, c *Copy, viewer kernel.OwnerID) (rc *sharingdomain.Recipient, err error) {
	if c.Owner == viewer {
		return nil, kernel.Invalid("that's you").WithFix("save a copy for yourself instead")
	}
	if blocked, err := eitherBlocks(ctx, r, viewer, c.Owner); err != nil || blocked {
		return nil, cmp.Or(err, noSuchPage())
	}
	rc, err = r.GetRecipient(ctx, c.ID, viewer)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if err == nil && rc.State == sharingdomain.ShareTakenOut {
		return nil, noSuchPage()
	}
	if err == nil && rc.State == sharingdomain.ShareAccepted {
		return rc, nil
	}
	if named, err := s.named(ctx, r, c.Owner); err != nil || !named {
		return nil, cmp.Or(err, noSuchPage())
	}
	return nil, s.doorOpen(c, viewer)
}

// doorOpen refuses a link that lets viewer not in any more.
func (s *Service) doorOpen(c *Copy, viewer kernel.OwnerID) error {
	if c.Page.Shut(s.d.Clock.Now()) {
		return errOff()
	}
	if c.Door.OnePerson && !c.Door.UsedAt.IsZero() && c.Door.UsedBy != viewer {
		return errUsed()
	}
	return nil
}

func eitherBlocks(ctx context.Context, r Repo, a, b kernel.OwnerID) (bool, error) {
	if blocked, err := r.IsBlocked(ctx, a, b); blocked || err != nil {
		return blocked, err
	}
	return r.IsBlocked(ctx, b, a)
}

// named reports whether others can see a handle of owner. Nobody is asked to
// accept something from somebody without one: their link waits, as a request
// does.
func (s *Service) named(ctx context.Context, r Repo, owner kernel.OwnerID) (bool, error) {
	if !s.publicMode() {
		return true, nil
	}
	p, err := r.GetProfile(ctx, owner)
	return p.Handle != "", err
}

func errUsed() error {
	return kernel.Conflict("this link was for one person, and somebody accepted it already").
		WithFix("ask who gave it to you for a new one").WithReason(kernel.ReasonUsed)
}

// CopyInvitation is what viewer sees at a copy's link before they accept: who
// sent it and what kind of thing it is, never its title. as is the handle
// accepting shows of viewer, "" where nobody has one.
func (s *Service) CopyInvitation(ctx context.Context, viewer kernel.OwnerID, token string) (it SharedItem, as string, err error) {
	c, err := s.byDoor(ctx, s.d.Store, token)
	if err != nil {
		return SharedItem{}, "", err
	}
	if _, err := s.admits(ctx, s.d.Store, c, viewer); err != nil {
		return SharedItem{}, "", err
	}
	if as, err = s.SeenAs(ctx, viewer); err != nil {
		return SharedItem{}, "", err
	}
	now := s.d.Clock.Now()
	it, err = s.sharedItem(ctx, c, sharingdomain.Recipient{CopyID: c.ID, Person: viewer, State: sharingdomain.ShareRequest, CreatedAt: now})
	return it, as, err
}

// SeenAs is the handle viewer has, or gets with the next thing they accept or
// send; "" where nobody has one.
func (s *Service) SeenAs(ctx context.Context, viewer kernel.OwnerID) (string, error) {
	p, err := s.keep(ctx, viewer, "")
	return cmp.Or(p.Handle, p.Kept), err
}

// SignedInAs is how viewer's own account is named to them alone: its handle, as
// SeenAs, and its confirmed email, "" without one.
func (s *Service) SignedInAs(ctx context.Context, viewer kernel.OwnerID) (handle, email string, err error) {
	if handle, err = s.SeenAs(ctx, viewer); err != nil {
		return "", "", err
	}
	a, err := s.d.Accounts.Get(ctx, viewer)
	if err != nil {
		return "", "", err
	}
	return handle, a.Email, nil
}

// AcceptCopyLink lets viewer in at a copy's link: the copy is in their Shared
// with you from now on. Accepted again, the answer is the same.
func (s *Service) AcceptCopyLink(ctx context.Context, viewer kernel.OwnerID, slug, as string) (SharedItem, error) {
	token := slugIn(strings.TrimSpace(slug))
	c, err := s.byDoor(ctx, s.d.Store, token)
	if err != nil {
		return SharedItem{}, err
	}
	if _, err := s.keep(ctx, viewer, ""); err != nil {
		return SharedItem{}, err
	}
	var rc *sharingdomain.Recipient
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := library.LockBoth(ctx, r, c.Owner, viewer); err != nil {
			return err
		}
		if err := r.CheckAccount(ctx, viewer); err != nil {
			return err
		}
		// Read again: under the locks nobody is let in beside a removal.
		if c, err = s.byDoor(ctx, r, token); err != nil {
			return err
		}
		if rc, err = s.admits(ctx, r, c, viewer); err != nil || rc != nil {
			return err
		}
		if err := s.letIn(ctx, r, rec, c, viewer); err != nil {
			return err
		}
		_, err = s.goLive(ctx, r, viewer, as)
		return err
	})
	if err != nil {
		return SharedItem{}, err
	}
	if rc == nil {
		if rc, err = s.d.Store.GetRecipient(ctx, c.ID, viewer); err != nil {
			return SharedItem{}, err
		}
	}
	return s.sharedItem(ctx, c, *rc)
}

// letIn stores that viewer accepted c. The caller holds both locks and asked admits.
func (s *Service) letIn(ctx context.Context, r Repo, rec *recorder, c *Copy, viewer kernel.OwnerID) error {
	now := s.d.Clock.Now()
	if c.Door.OnePerson && c.Door.UsedAt.IsZero() {
		first, err := r.UseDoor(ctx, c, viewer, now)
		if err != nil {
			return err
		}
		if !first {
			return errUsed()
		}
	}
	in, err := r.AcceptCopy(ctx, c.ID, viewer, now)
	if err != nil {
		return err
	}
	if !in {
		return noSuchPage()
	}
	if err := rec.add(ctx, viewer, sharingdomain.EventShareDecided, "", c.ID, now); err != nil {
		return err
	}
	if original := s.artifactHere(c); original != "" {
		return rec.add(ctx, c.Owner, sharingdomain.EventCopyChanged, original, c.ID, now)
	}
	return nil
}

func (s *Service) sharedItem(ctx context.Context, c *Copy, rc sharingdomain.Recipient) (SharedItem, error) {
	return s.ownItem(ctx, &Shared{Copy: *c, Recipient: rc})
}

// keyLinkCopy is a copy by link that k made.
func (s *Service) keyLinkCopy(ctx context.Context, r Repo, k *sharingdomain.HostKey, id string) (*Copy, error) {
	c, err := s.keyCopy(ctx, r, k, id)
	if err == nil && c.Audience != sharingdomain.AudienceLink {
		return nil, kernel.Invalid("only a copy by link says who accepted it")
	}
	return c, err
}

// ReceiveReaders is who accepted a copy by link that k made: their handle and
// name, never an email. Who took it out of their own library since is still
// named, so the sender doesn't learn that they did.
func (s *Service) ReceiveReaders(ctx context.Context, k *sharingdomain.HostKey, id, after string) (CopyReaders, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return CopyReaders{}, err
	}
	from, err := readerCursor(after)
	if err != nil {
		return CopyReaders{}, err
	}
	c, err := s.keyLinkCopy(ctx, s.d.Store, k, id)
	if err != nil {
		return CopyReaders{}, err
	}
	rows, err := s.d.Store.ListCopyReaders(ctx, c.ID, from, readersPage+1)
	if err != nil {
		return CopyReaders{}, err
	}
	out := CopyReaders{State: sharingdomain.CopySent, OnePerson: c.Door.OnePerson, Used: !c.Door.UsedAt.IsZero(), People: []CopyReader{}}
	if s.TakenDown(c) {
		out.State = sharingdomain.CopyTakenDown
	}
	if len(rows) > readersPage {
		rows = rows[:readersPage]
		last := rows[readersPage-1]
		out.Next = strconv.FormatInt(last.At.UnixMilli(), 10) + "." + string(last.Person.Owner)
	}
	v, err := s.viewer(ctx, c.Owner)
	if err != nil {
		return CopyReaders{}, err
	}
	for _, x := range rows {
		p := v.person(x.Person)
		out.People = append(out.People, CopyReader{ID: p.ID, Handle: p.Handle, Name: p.Name, AcceptedAt: kernel.Millis(x.At)})
	}
	return out, nil
}

func readerCursor(after string) (ReaderCursor, error) {
	if after == "" {
		return ReaderCursor{}, nil
	}
	at, person, ok := strings.Cut(after, ".")
	ms, err := strconv.ParseInt(at, 10, 64)
	if !ok || err != nil || ms <= 0 {
		return ReaderCursor{}, kernel.Invalid("after is not one this server gave").WithFix("read from the beginning")
	}
	return ReaderCursor{AcceptedAt: timeOf(ms), Person: kernel.OwnerID(person)}, nil
}

// ReceiveTakeOut takes a copy by link that k made from one person. Neither the
// link nor a new one brings them back; asked again nothing changes.
func (s *Service) ReceiveTakeOut(ctx context.Context, k *sharingdomain.HostKey, id, person string) error {
	if err := s.checkActive(k.Owner); err != nil {
		return err
	}
	reader := kernel.OwnerID(person)
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := library.LockBoth(ctx, r, k.Owner, reader); err != nil {
			return err
		}
		c, err := s.keyLinkCopy(ctx, r, k, id)
		if err != nil {
			return err
		}
		rc, err := r.GetRecipient(ctx, c.ID, reader)
		if kernel.Is(err, kernel.KindNotFound) {
			return kernel.NotFound("nobody with this id accepted the copy")
		}
		if err != nil {
			return err
		}
		had, now := rc.Visible(), s.d.Clock.Now()
		rc.TakeOut(now)
		if err := r.UpdateRecipient(ctx, rc); err != nil || !had {
			return err
		}
		return rec.add(ctx, reader, sharingdomain.EventCopyTakenBack, "", c.ID, now)
	})
}
