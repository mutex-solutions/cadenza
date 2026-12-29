package sharing

import (
	"context"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A copy by link, on the side of the artifact's owner. The copy is frozen on
// a share host, and whoever signs in there and accepts it at its link keeps it
// until it is taken back. The host knows who they are; this server asks it.

// CopyLink freezes a version on a share host and returns the link to accept it at.
func (s *Service) CopyLink(ctx context.Context, owner kernel.OwnerID, artifactID string, in CopyLinkInput) (SentCopy, error) {
	h, err := s.host(ctx, s.d.Store, owner, in.HostID)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return SentCopy{}, err
	}
	if err := notDown(ctx, s.d.Store, owner, artifactID); err != nil {
		return SentCopy{}, err
	}
	first, err := copyLinkID(owner, artifactID, in)
	if err != nil {
		return SentCopy{}, err
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, owner, artifactID, in.Version)
	if err != nil {
		return SentCopy{}, err
	}
	sent := sharingdomain.NewSent(original(owner, artifactID, snap), sharingdomain.AudienceLink, false, s.d.Clock.Now())
	sent.HostID, sent.SyncSet, sent.Pressed = h.ID, true, true
	if sent.Name, err = pageName(in.Name); err != nil {
		return SentCopy{}, err
	}
	release, err := s.claimCopy(sent)
	if err != nil {
		return SentCopy{}, err
	}
	defer release()
	made, id, err := s.madeBefore(ctx, owner, first)
	if err != nil {
		return SentCopy{}, err
	}
	if made != nil {
		return s.sentWire(ctx, made, h.Name)
	}
	sent.ID = id
	if err := sent.Page.Set(sharingdomain.PageChange{EndsAt: &in.EndsAt, EndsInDays: in.EndsInDays}, s.d.Clock.Now()); err != nil {
		return SentCopy{}, err
	}
	if err := s.roomForLink(ctx, sent); err != nil {
		return SentCopy{}, err
	}
	if err := s.checkCopyLinks(ctx, h); err != nil {
		return SentCopy{}, err
	}
	keepsIDs, err := s.pushFiles(ctx, owner, Conn{URL: h.URL, Key: h.Key}, &snap)
	if err != nil {
		return SentCopy{}, err
	}
	out := s.incoming(sharingdomain.AudienceLink, "", artifactID, snap)
	out.EndsAt, out.OnePerson, out.As = endMillis(sent.Page), in.OnePerson, in.As
	out.EndsInDays = in.EndsInDays
	if _, err := s.createOn(ctx, h, sent, out, keepsIDs, false); err != nil {
		return SentCopy{}, err
	}
	return s.sentWire(ctx, sent, h.Name)
}

// copyLinkID is the id of the link one press of Copy link makes. It stands for
// everything that makes it another link.
func copyLinkID(owner kernel.OwnerID, artifactID string, in CopyLinkInput) (string, error) {
	if !sendIDForm.MatchString(in.SendID) {
		return "", kernel.Invalid("send_id must be 8 to 64 letters, digits, dashes or underscores")
	}
	return kernel.DerivedID("sc", strings.Join([]string{"copy-link", string(owner), in.SendID, artifactID, in.HostID,
		strconv.Itoa(in.Version), strconv.FormatBool(in.OnePerson)}, " ")), nil
}

func (s *Service) roomForLink(ctx context.Context, sent *sharingdomain.Sent) error {
	active, err := s.d.Store.ListActiveSent(ctx, sent.Owner, sent.ArtifactID)
	if err != nil {
		return err
	}
	n := 0
	for i := range active {
		if active[i].Audience == sharingdomain.AudienceLink && active[i].ID != sent.ID {
			n++
		}
	}
	if n >= sharingdomain.MaxCopyLinks {
		return kernel.Invalid("this artifact has %d copies by link, the most allowed", n).
			WithFix("take one back first").WithReason(kernel.ReasonTooMany)
	}
	return nil
}

// checkCopyLinks refuses a host from before copies by link.
func (s *Service) checkCopyLinks(ctx context.Context, h *sharingdomain.Host) error {
	can, err := s.hostCan(ctx, h)
	if err != nil {
		return err
	}
	if !can.CopyLinks {
		return kernel.Conflict("%s is an older server: it can't hold a copy by link", h.Name).
			WithFix("send the copy to a person instead, or ask for an upgrade of %s", h.Name).WithReason(kernel.ReasonOldHost)
	}
	return nil
}

// CopyReaders is who accepted a copy by its link, as its host says now, after
// the last one read ("" for the first page).
func (s *Service) CopyReaders(ctx context.Context, owner kernel.OwnerID, id, after string) (CopyReaders, error) {
	sent, r, conn, err := s.linkHost(ctx, owner, id)
	if err != nil {
		return CopyReaders{}, err
	}
	if !s.isHere(conn.URL) {
		leave, err := s.asking.enter(ctx, owner)
		if err != nil {
			return CopyReaders{}, err
		}
		defer leave()
	}
	look := s.looks.start(sent.ID)
	defer look.end()
	out, err := r.Readers(ctx, conn, sent.RemoteID, after)
	if err == nil {
		s.learnTakenDown(ctx, sent, look, out.State == sharingdomain.CopyTakenDown)
	}
	return out, err
}

// TakeOutReader takes a copy by link from one person who accepted it. The
// others keep it, and the link brings this person back never again.
func (s *Service) TakeOutReader(ctx context.Context, owner kernel.OwnerID, id, person string) error {
	sent, r, conn, err := s.linkHost(ctx, owner, id)
	if err != nil {
		return err
	}
	if err := r.TakeOut(ctx, conn, sent.RemoteID, person); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx) // the host did it, whoever asked is still there or not
	now := s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := traceSent(ctx, r, sent, sentAct{librarydomain.TraceCopyReader, library.ByPerson(owner)}, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, now)
	})
}

// linkHost is a copy by link of the owner's, and how to ask its host about it.
func (s *Service) linkHost(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Sent, LinkRemote, Conn, error) {
	sent, err := s.page(ctx, owner, id)
	if err != nil {
		return nil, nil, Conn{}, err
	}
	if sent.Audience != sharingdomain.AudienceLink {
		return nil, nil, Conn{}, kernel.Invalid("only a copy by link says who accepted it")
	}
	h, err := s.host(ctx, s.d.Store, owner, sent.HostID)
	if err != nil {
		return nil, nil, Conn{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return nil, nil, Conn{}, err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	r, ok := s.remote(conn).(LinkRemote)
	if !ok {
		return nil, nil, Conn{}, kernel.Unavailable("%s can't say who accepted a copy", h.Name)
	}
	return sent, r, conn, nil
}

// copyLinkState is linkState for a copy by link. Its page asks everybody to
// sign in, whatever is there, so its host is asked for the copy instead.
func (s *Service) copyLinkState(ctx context.Context, sent *sharingdomain.Sent) LinkState {
	_, r, conn, err := s.linkHost(ctx, sent.Owner, sent.ID)
	if err != nil {
		return LinkUnknown
	}
	out, err := r.Readers(ctx, conn, sent.RemoteID, "")
	if ctx.Err() == nil || err == nil {
		s.looks.heard(sent.HostID, !kernel.Is(err, kernel.KindUnavailable), s.d.Clock.Now())
	}
	switch {
	case err != nil:
		return LinkUnknown
	case out.State == sharingdomain.CopyTakenDown:
		return LinkTakenDown
	}
	return LinkUp
}

// downHere marks w, which shows sent, when an admin here took its copy down.
// For a copy by link that is of the copy's own address, not of its link.
func (s *Service) downHere(ctx context.Context, sent *sharingdomain.Sent, w SentCopy) (SentCopy, error) {
	if sent.Audience != sharingdomain.AudienceLink || sent.Removed() || !s.linkHere(sent.Link) {
		return s.takenDown(w), nil
	}
	c, err := s.d.Store.GetCopy(ctx, sent.RemoteID)
	if kernel.Is(err, kernel.KindNotFound) {
		return w, nil
	}
	if err == nil && c.Owner == sent.Owner && s.TakenDown(c) {
		w.State = sharingdomain.CopyTakenDown
	}
	return w, err
}
