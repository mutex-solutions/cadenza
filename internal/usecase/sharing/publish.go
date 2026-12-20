package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Publish sends a frozen copy of the chosen version (or the latest) to a
// share host and returns its public link (R26). Nothing else leaves this
// server.
func (s *Service) Publish(ctx context.Context, owner kernel.OwnerID, artifactID string, in PublishInput) (SentCopy, error) {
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
	return s.publish(ctx, h, outgoing{owner: owner, artifactID: artifactID, snap: snap, sync: in.Sync})
}

// checkSyncVersion refuses Keep in sync on an older version: a sync would
// immediately replace the chosen version with the latest (R28).
func (s *Service) checkSyncVersion(ctx context.Context, owner kernel.OwnerID, artifactID string, version int, sync bool) error {
	if !sync || version == 0 {
		return nil
	}
	latest, err := s.d.Artifacts.LatestVersion(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	if version < latest {
		return kernel.Invalid("cannot keep version %d in sync: version %d is the latest", version, latest).
			WithFix("turn off Keep in sync, or share the latest version")
	}
	return nil
}

// outgoing is a copy about to leave: whose artifact, the version frozen,
// whether it follows the original, and the agent it is sent by ("" for
// the owner).
type outgoing struct {
	owner      kernel.OwnerID
	artifactID string
	snap       library.Snapshot
	sync       bool
	sentBy     string
	// sentID is the stable id of the sent copy for an owner-approved request
	// that may be retried; empty for other copies.
	sentID string
	// ownWork: an agent published its own work without asking, which
	// notifies the owner (copy.published).
	ownWork bool
}

// original is the version a copy of snap is made from.
func original(owner kernel.OwnerID, artifactID string, snap library.Snapshot) sharingdomain.Original {
	return sharingdomain.Original{Owner: owner, ArtifactID: artifactID, Title: snap.Title, Version: snap.Version}
}

func (s *Service) publish(ctx context.Context, h *sharingdomain.Host, o outgoing) (SentCopy, error) {
	owner, artifactID, snap, sync, sentBy := o.owner, o.artifactID, o.snap, o.sync, o.sentBy
	if !h.Publishes {
		return SentCopy{}, kernel.Forbidden("this server doesn't publish to %s", h.Name).
			WithFix("turn on \"publishes copies here\" in Settings → Sources → %s", h.Name)
	}
	latest, err := s.latestVersion(ctx, owner, artifactID, snap.Version)
	if err != nil {
		return SentCopy{}, err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	if err := s.pushFiles(ctx, owner, conn, snap.Files); err != nil {
		return SentCopy{}, err
	}
	out, err := s.remote(conn).Create(ctx, conn, s.incoming(sharingdomain.AudiencePublic, "", sentBy, artifactID, snap))
	if err != nil {
		return SentCopy{}, err
	}
	sent := sharingdomain.NewSent(original(owner, artifactID, snap), sharingdomain.AudiencePublic, sync, s.d.Clock.Now())
	if o.sentID != "" {
		sent.ID = o.sentID
	}
	sent.HostID, sent.RemoteID, sent.Link, sent.SentBy = h.ID, out.ID, out.Link, sentBy
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		if o.ownWork {
			if err := rec.add(ctx, owner, eventlogdomain.EventCopyPublished, artifactID, sent.ID, sent.CreatedAt); err != nil {
				return err
			}
		}
		return rec.add(ctx, owner, sharingdomain.EventCopyChanged, artifactID, sent.ID, sent.CreatedAt)
	})
	if err != nil {
		return SentCopy{}, err
	}
	return sentView(sent, h.Name, latest, sharingdomain.Seen{}), nil
}

// incoming is the copy as a host receives it, with its origin (R92).
func (s *Service) incoming(audience, to, sentBy, artifactID string, snap library.Snapshot) IncomingCopy {
	c := contentOf(snap)
	return IncomingCopy{Audience: audience, To: to, SentBy: sentBy, Content: c,
		Origin: CopyOrigin{Source: s.d.BaseURL, ArtifactID: artifactID, Version: c.Version, Author: c.Author, At: kernel.Millis(s.d.Clock.Now())}}
}

// pushFiles copies the version's files to the host, reading them here
// through short-lived signed links.
func (s *Service) pushFiles(ctx context.Context, owner kernel.OwnerID, c Conn, refs []media.FileRef) error {
	if len(refs) == 0 {
		return nil
	}
	srcs := make([]FileSource, 0, len(refs))
	for _, ref := range refs {
		u, err := s.d.Files.DownloadURL(ctx, owner, ref.SHA256)
		if err != nil {
			return err
		}
		srcs = append(srcs, FileSource{Ref: ref, URL: u.URL})
	}
	return s.remote(c).Upload(ctx, c, srcs)
}
