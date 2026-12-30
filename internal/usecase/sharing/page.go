package sharing

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A public page has a name, an end and a switch, and its link can be reset.
// Its host decides who gets in, so it is asked first; this server keeps what
// the host said for the owner's list, and the name for itself.

// SetPage sets a public page: its name, its end, and whether it is on. With
// nothing to set it only reads what the host has, which can differ after an
// answer was lost.
func (s *Service) SetPage(ctx context.Context, owner kernel.OwnerID, id string, in CopySetInput) (SentCopy, error) {
	return s.changePage(ctx, owner, id, func(sent *sharingdomain.Sent) (*IncomingCopySet, error) {
		if in.Name != nil {
			name, err := pageName(*in.Name)
			if err != nil {
				return nil, err
			}
			sent.Name = name
			if in.On == nil && in.EndsAt == nil && in.EndsInDays == nil {
				return nil, nil // the name stays here
			}
		}
		if err := sent.Page.Set(sharingdomain.PageChange{On: in.On, EndsAt: in.EndsAt, EndsInDays: in.EndsInDays}, s.d.Clock.Now()); err != nil {
			return nil, err
		}
		out := &IncomingCopySet{On: in.On, EndsAt: in.EndsAt, EndsInDays: in.EndsInDays}
		if in.EndsInDays != nil {
			// For a host that doesn't know days yet.
			out.EndsAt = ptr(endMillis(sent.Page))
		}
		return out, nil
	})
}

// RenewPage resets a public page's link. Repeating the call with the old link
// returns the new link. Omitting the old link resets the current one every time.
func (s *Service) RenewPage(ctx context.Context, owner kernel.OwnerID, id, old string) (SentCopy, error) {
	return s.changePage(ctx, owner, id, func(sent *sharingdomain.Sent) (*IncomingCopySet, error) {
		return &IncomingCopySet{Renew: cmp.Or(old, sent.Link)}, nil
	})
}

// HostCan asks a share host what it is able to do, for an app that waits.
func (s *Service) HostCan(ctx context.Context, owner kernel.OwnerID, id string) (ShareHostCan, error) {
	ctx, endAction := s.action(ctx, owner)
	defer endAction()
	h, err := s.askable(ctx, owner, id)
	if err != nil {
		return ShareHostCan{}, err
	}
	return s.hostCan(ctx, h)
}

// askable returns the owner's share host if this server may ask it.
func (s *Service) askable(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Host, error) {
	h, err := s.host(ctx, s.d.Store, owner, id)
	if err != nil {
		return nil, err
	}
	return h, s.checkHosted(h.URL)
}

// changePage applies change to a page, tells its host what change returns (nil
// is nothing) and keeps what the host has then, one call at a time
// for a page, so that this server and the host end with the same.
func (s *Service) changePage(ctx context.Context, owner kernel.OwnerID, id string, change func(*sharingdomain.Sent) (*IncomingCopySet, error)) (SentCopy, error) {
	claim := "page " + id
	if !s.claim(claim) {
		return SentCopy{}, kernel.Conflict("this page is being changed right now").WithFix("wait a moment, then try again")
	}
	defer s.unclaim(claim)
	sent, err := s.page(ctx, owner, id)
	if err != nil {
		return SentCopy{}, err
	}
	was := *sent
	set, err := change(sent)
	if err != nil {
		return SentCopy{}, err
	}
	start := s.action
	if closesPage(was.Page, sent.Page, set) {
		start = s.closingAction
	}
	ctx, endAction := start(ctx, owner)
	defer endAction()
	return s.applyPage(ctx, was, sent, set)
}

func closesPage(before, after sharingdomain.Page, set *IncomingCopySet) bool {
	if set == nil || set.Renew != "" || set.On != nil && *set.On {
		return false
	}
	if set.EndsAt != nil || set.EndsInDays != nil {
		return !after.EndsAt.IsZero() && (before.EndsAt.IsZero() || after.EndsAt.Before(before.EndsAt))
	}
	return set.On != nil
}

// applyPage is changePage once sent has the change; was is how it was before.
func (s *Service) applyPage(ctx context.Context, was sharingdomain.Sent, sent *sharingdomain.Sent, set *IncomingCopySet) (SentCopy, error) {
	if set != nil {
		out, err := s.setOnHost(ctx, sent, *set)
		if err != nil {
			return SentCopy{}, err
		}
		sent.Link, sent.Page = out.Link, sharingdomain.Page{EndsAt: timeOf(out.EndsAt), OffAt: timeOf(out.OffAt)}
		ctx = context.WithoutCancel(ctx) // the host did it, whoever asked is still there or not
	}
	sent.UpdatedAt = s.d.Clock.Now()
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.SetSentPage(ctx, sent); err != nil {
			return err
		}
		if did := changedOf(&was, sent); did != "" {
			if err := traceSent(ctx, r, sent, sentAct{did, library.ByPerson(sent.Owner)}, sent.UpdatedAt); err != nil {
				return err
			}
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, sent.UpdatedAt)
	})
	if kernel.Is(err, kernel.KindNotFound) {
		return SentCopy{}, errCopyRemoved()
	}
	if err != nil {
		return SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

// page is a public page or a copy by link of the owner's that its host confirmed.
func (s *Service) page(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Sent, error) {
	sent, err := s.sent(ctx, owner, id)
	switch {
	case err != nil:
		return nil, err
	case sent.Audience == sharingdomain.AudiencePerson:
		return nil, kernel.Invalid("this copy was sent to a person: only a public page or a copy by link can be set").WithFix("take the copy back instead")
	case sent.Removed():
		return nil, errCopyRemoved()
	case sent.Unfinished():
		return nil, errUnconfirmed()
	}
	return sent, nil
}

func (s *Service) setOnHost(ctx context.Context, sent *sharingdomain.Sent, in IncomingCopySet) (IncomingCopyOutput, error) {
	h, err := s.host(ctx, s.d.Store, sent.Owner, sent.HostID)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return IncomingCopyOutput{}, err
	}
	// Closing asks the host directly, without a separate capability request.
	closing := s.isClosing(ctx)
	if !closing {
		if err := s.checkSetsPages(ctx, h); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	out, err := s.pageRemote(conn).SetPage(ctx, conn, sent.RemoteID, in)
	if closing && kernel.Is(err, kernel.KindNotFound) {
		// A missing endpoint can mean a host from before page settings.
		if why := s.checkSetsPages(s.automatic(ctx, sent.Owner), h); kernel.HasReason(why, kernel.ReasonOldHost) {
			return IncomingCopyOutput{}, why
		}
	}
	if err == nil && out.Link == "" {
		err = kernel.Unavailable("%s did not say where the page is now", h.Name)
	}
	return out, err
}

// pageRemote is the part of a host's Remote that sets pages, nil without one.
func (s *Service) pageRemote(c Conn) PageRemote {
	r, _ := s.remote(c).(PageRemote)
	return r
}

// checkSetsPages refuses a host from before pages had an end and a switch.
func (s *Service) checkSetsPages(ctx context.Context, h *sharingdomain.Host) error {
	can, err := s.hostCan(ctx, h)
	if err != nil {
		return err
	}
	if !can.SetPages {
		return kernel.Conflict("%s is an older server: it can't end a page, switch it off or reset its link", h.Name).
			WithFix("Unpublish works there; to set a page, ask for an upgrade of %s", h.Name).WithReason(kernel.ReasonOldHost)
	}
	return nil
}

func (s *Service) hostCan(ctx context.Context, h *sharingdomain.Host) (ShareHostCan, error) {
	conn := Conn{URL: h.URL, Key: h.Key}
	r := s.pageRemote(conn)
	if r == nil {
		return ShareHostCan{}, nil
	}
	return r.Can(ctx, conn)
}

// ReceiveSet sets a public copy or a copy by link that k made: its end, its
// switch or its address.
func (s *Service) ReceiveSet(ctx context.Context, k *sharingdomain.HostKey, id string, in IncomingCopySet) (IncomingCopyOutput, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return IncomingCopyOutput{}, err
	}
	var c *Copy
	changed := false
	err := s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.LockOwner(ctx, k.Owner); err != nil {
			return err
		}
		var err error
		if c, err = s.keyCopy(ctx, r, k, id); err != nil {
			return err
		}
		if c.Audience == sharingdomain.AudiencePerson {
			return kernel.Invalid("only a public copy or a copy by link can be set")
		}
		slug, page := c.Slug, c.Page
		if err := c.Page.Set(sharingdomain.PageChange{On: in.On, EndsAt: in.EndsAt, EndsInDays: in.EndsInDays}, s.d.Clock.Now()); err != nil {
			return err
		}
		if err := s.renewAddress(ctx, r, c, in.Renew); err != nil {
			return err
		}
		// Who accepted a copy by link keeps it whatever becomes of the link.
		changed = c.Audience == sharingdomain.AudiencePublic && (c.Slug != slug || c.Page != page)
		return r.SetCopyPage(ctx, c)
	})
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	if changed {
		// Those who were told about the page see its address and whether it opens.
		if err := s.TellReadersOfCopy(ctx, c.ID); err != nil {
			s.log.WarnContext(ctx, "telling the readers of a page that it changed", "copy", c.ID, "error", err)
		}
	}
	return s.setTo(ctx, c)
}

// setTo is what c is set to now, for the server that made it.
func (s *Service) setTo(ctx context.Context, c *Copy) (IncomingCopyOutput, error) {
	state := sharingdomain.CopyPublic
	if c.Audience == sharingdomain.AudienceLink {
		state = sharingdomain.CopySent
	}
	if s.TakenDown(c) {
		state = sharingdomain.CopyTakenDown
	}
	link, err := s.address(ctx, c)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	out := IncomingCopyOutput{ID: c.ID, Link: link, State: state, EndsAt: endMillis(c.Page)}
	if !c.Page.OffAt.IsZero() {
		out.OffAt = c.Page.OffAt.UnixMilli()
	}
	return out, nil
}

// timeOf is ms as a time, the zero time for 0.
func timeOf(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// slugIn is the last part of a copy's link.
func slugIn(link string) string { return link[strings.LastIndexByte(link, '/')+1:] }

// checkMoves refuses a link reset for a page while it or one of its files is
// taken down: a takedown is of an address and holds until it is answered.
func (s *Service) checkMoves(c *Copy) error {
	if s.TakenDown(c) {
		return errPageDown()
	}
	for _, f := range copyFiles(c.Content) {
		for _, sha := range []string{f.SHA256, f.PreviewSHA256} {
			if sha != "" && s.isDown(c.path()+"/files/"+sha) {
				return kernel.Conflict("an admin took a file of this page down after a report, so you can't reset its link").
					WithFix("answer the report, or unpublish the page")
			}
		}
	}
	return nil
}

func errPageDown() error {
	return kernel.Conflict("an admin took this page down after a report, so you can't reset it").
		WithFix("answer the report, or unpublish the page")
}

func pageName(name string) (string, error) {
	name = textform.Compose(strings.TrimSpace(name))
	return name, kernel.CheckChars("name", name, sharingdomain.MaxPageName)
}

// pageSendID is the id of the page one press of Publish makes. It also stands
// for the artifact, the host and the version: another of them is another page.
func pageSendID(owner kernel.OwnerID, artifactID string, in PublishInput) (string, error) {
	if !sendIDForm.MatchString(in.SendID) {
		return "", kernel.Invalid("send_id must be 8 to 64 letters, digits, dashes or underscores")
	}
	return kernel.DerivedID("sc", strings.Join([]string{"publish", string(owner), in.SendID, artifactID, in.HostID, strconv.Itoa(in.Version)}, " ")), nil
}

// madeBefore is the page an earlier call of the same publish made, nil for
// none, and the id the page gets then. createOn gives a page the next id when
// its host had removed the first.
func (s *Service) madeBefore(ctx context.Context, owner kernel.OwnerID, first string) (made *sharingdomain.Sent, id string, err error) {
	id = first
	for {
		x, err := s.d.Store.GetSent(ctx, owner, id)
		switch {
		case kernel.Is(err, kernel.KindNotFound) && id == first:
			return nil, id, nil
		case kernel.Is(err, kernel.KindNotFound):
			return nil, "", kernel.NotFound("this page was published and then removed").WithFix("publish it again to make a new one")
		case err != nil:
			return nil, "", err
		case x.Unfinished():
			return nil, id, nil // its host never answered: asking again finishes it
		case !x.Removed():
			return x, id, nil
		}
		id = nextCopyID(id)
	}
}
