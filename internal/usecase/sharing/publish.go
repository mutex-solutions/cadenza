package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Publish sends a frozen copy of the chosen version (or the latest) to a
// share host and returns its public link. Nothing else leaves this
// server.
func (s *Service) Publish(ctx context.Context, owner kernel.OwnerID, artifactID string, in PublishInput) (SentCopy, error) {
	ctx, endAction := s.action(ctx, owner)
	defer endAction()
	h, err := s.host(ctx, s.d.Store, owner, in.HostID)
	if err != nil {
		return SentCopy{}, err
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, owner, artifactID, in.Version)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.checkSyncVersion(ctx, owner, artifactID, in.Version, in.Sync); err != nil {
		return SentCopy{}, err
	}
	o := outgoing{owner: owner, artifactID: artifactID, snap: snap, sync: in.Sync}
	if o.name, err = pageName(in.Name); err != nil {
		return SentCopy{}, err
	}
	if err := o.page.Set(sharingdomain.PageChange{EndsAt: &in.EndsAt, EndsInDays: in.EndsInDays}, s.d.Clock.Now()); err != nil {
		return SentCopy{}, err
	}
	o.endsInDays = in.EndsInDays
	if in.SendID != "" {
		if o.sendID, err = pageSendID(owner, artifactID, in); err != nil {
			return SentCopy{}, err
		}
	}
	return s.publish(ctx, h, o)
}

// checkSyncVersion refuses Keep up to date on an older version: a sync would
// immediately replace the chosen version with the latest.
func (s *Service) checkSyncVersion(ctx context.Context, owner kernel.OwnerID, artifactID string, version int, sync bool) error {
	if !sync || version == 0 {
		return nil
	}
	latest, err := s.d.Artifacts.LatestVersion(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	if version < latest {
		return kernel.Invalid("cannot keep version %d up to date: version %d is the latest", version, latest).
			WithFix("turn off Keep up to date, or share the latest version")
	}
	return nil
}

// outgoing is a copy about to leave: whose artifact, the version frozen,
// whether it follows the original, and the agent it is sent by on which
// computer ("" for the owner).
type outgoing struct {
	owner      kernel.OwnerID
	artifactID string
	snap       library.Snapshot
	sync       bool
	sentBy     string
	machineID  string
	// sentID is the stable id of the sent copy for an owner-approved request
	// that may be retried; empty for other copies.
	sentID string
	// sendID is the id of the page this press of Publish makes; empty without one.
	sendID string
	name   string
	page   sharingdomain.Page
	// endsInDays is what page's end was chosen as; its host counts it again.
	endsInDays *int
	// unasked: an agent published it without asking, which notifies the
	// owner (copy.published).
	unasked bool
}

func original(owner kernel.OwnerID, artifactID string, snap library.Snapshot) sharingdomain.Original {
	return sharingdomain.Original{Owner: owner, ArtifactID: artifactID, Title: snap.Title, Version: snap.Version}
}

func (s *Service) publish(ctx context.Context, h *sharingdomain.Host, o outgoing) (SentCopy, error) {
	owner, artifactID, snap := o.owner, o.artifactID, o.snap
	if !h.Publishes {
		return SentCopy{}, kernel.Forbidden("publishing to %s is turned off", h.Name).
			WithFix("turn it on in Settings → Sharing → %s", h.Name)
	}
	if err := s.checkHosted(h.URL); err != nil {
		return SentCopy{}, err
	}
	if err := notDown(ctx, s.d.Store, owner, artifactID); err != nil {
		return SentCopy{}, err
	}
	sent := sharingdomain.NewSent(original(owner, artifactID, snap), sharingdomain.AudiencePublic, o.sync, s.d.Clock.Now())
	if o.sentID != "" {
		sent.ID = o.sentID
	}
	sent.HostID, sent.Name, sent.Page = h.ID, o.name, o.page
	sent.SentBy, sent.MachineID, sent.SyncSet = o.sentBy, o.machineID, !o.unasked
	release, err := s.claimCopy(sent)
	if err != nil {
		return SentCopy{}, err
	}
	defer release()
	if o.sendID != "" {
		made, id, err := s.madeBefore(ctx, owner, o.sendID)
		if err != nil {
			return SentCopy{}, err
		}
		if made != nil {
			return s.sentWire(ctx, made, h.Name)
		}
		sent.ID, sent.Pressed = id, true
	}
	if !o.page.EndsAt.IsZero() {
		if err := s.checkSetsPages(ctx, h); err != nil {
			return SentCopy{}, err
		}
	}
	latest, err := s.latestVersion(ctx, owner, artifactID, snap.Version)
	if err != nil {
		return SentCopy{}, err
	}
	keepsIDs, err := s.pushFiles(ctx, owner, Conn{URL: h.URL, Key: h.Key}, &snap)
	if err != nil {
		return SentCopy{}, err
	}
	in := s.incoming(sharingdomain.AudiencePublic, "", artifactID, snap)
	in.EndsAt, in.EndsInDays = endMillis(o.page), o.endsInDays
	if _, err := s.createOn(ctx, h, sent, in, keepsIDs, o.unasked); err != nil {
		return SentCopy{}, err
	}
	return sentView(sent, h.Name, latest, sharingdomain.Seen{}), nil
}

func (s *Service) incoming(audience, to, artifactID string, snap library.Snapshot) IncomingCopy {
	return IncomingCopy{Audience: audience, To: to, Content: contentOf(snap),
		Origin: CopyOrigin{Source: s.d.BaseURL, ArtifactID: artifactID, Version: snap.Version, At: kernel.Millis(s.d.Clock.Now())}}
}

// pushFiles copies the version's files to the host and reports whether the
// host keeps the ids of the copies it is sent. It asks with no files too, to
// learn that: a host that keeps no ids refuses an empty list.
func (s *Service) pushFiles(ctx context.Context, owner kernel.OwnerID, c Conn, snap *library.Snapshot) (keepsIDs bool, err error) {
	srcs, err := s.filesFor(ctx, owner, c, snap)
	if err != nil {
		return false, err
	}
	return s.uploadFiles(ctx, c, srcs)
}

// filesFor are the version's files as the host takes them, with their sizes
// and short-lived signed links to read them here.
func (s *Service) filesFor(ctx context.Context, owner kernel.OwnerID, c Conn, snap *library.Snapshot) ([]FileSource, error) {
	refs, needSize, err := s.forHost(ctx, c, snap)
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return []FileSource{}, nil
	}
	own := linkbase.WithFiles(ctx, "") // this server follows these links itself
	urls, err := s.d.Files.CopyDownloads(own, owner, refs, needSize)
	if err != nil {
		return nil, err
	}
	srcs := make([]FileSource, len(refs))
	for i, ref := range refs {
		srcs[i] = FileSource{Ref: ref, URL: urls[i].URL}
	}
	return srcs, nil
}

func (s *Service) uploadFiles(ctx context.Context, c Conn, srcs []FileSource) (bool, error) {
	keepsIDs, err := s.remote(c).Upload(ctx, c, srcs)
	if len(srcs) == 0 && kernel.Is(err, kernel.KindInvalid) {
		return false, nil
	}
	return keepsIDs, err
}
