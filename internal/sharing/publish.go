package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Publish sends a frozen copy of the artifact's latest version to a share
// host and returns its public link (R26). Nothing else leaves this server.
func (s *Service) Publish(ctx context.Context, owner kernel.OwnerID, artifactID string, in spec.PublishInput) (spec.SentCopy, error) {
	h, err := s.host(ctx, s.store, owner, in.HostID)
	if err != nil {
		return spec.SentCopy{}, err
	}
	snap, err := s.artifacts.Snapshot(ctx, owner, artifactID)
	if err != nil {
		return spec.SentCopy{}, err
	}
	return s.publish(ctx, owner, h, artifactID, snap, in.Sync, "")
}

func (s *Service) publish(ctx context.Context, owner kernel.OwnerID, h *Host, artifactID string, snap library.Snapshot,
	sync bool, sentBy string) (spec.SentCopy, error) {
	if !h.Publishes {
		return spec.SentCopy{}, kernel.Forbidden("this server doesn't publish to %s", h.Name).
			WithFix("turn on \"publishes copies here\" in Settings → Sources → %s", h.Name)
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	if err := s.pushFiles(ctx, owner, conn, snap.Files); err != nil {
		return spec.SentCopy{}, err
	}
	out, err := s.remote.Create(ctx, conn, s.incoming(spec.AudiencePublic, "", sentBy, artifactID, snap))
	if err != nil {
		return spec.SentCopy{}, err
	}
	sent := NewSent(owner, artifactID, snap.Content.Title, spec.AudiencePublic, snap.Content.Version, sync, s.clock.Now())
	sent.HostID, sent.RemoteID, sent.Link, sent.SentBy = h.ID, out.ID, out.Link, sentBy
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.CreateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, owner, spec.EventCopyChanged, artifactID, sent.ID, sent.CreatedAt)
	})
	if err != nil {
		return spec.SentCopy{}, err
	}
	return sent.Wire(h.Name, snap.Content.Version, Seen{}), nil
}

// incoming is the copy as a host receives it, with its origin (R92).
func (s *Service) incoming(audience, to, sentBy, artifactID string, snap library.Snapshot) spec.IncomingCopy {
	c := snap.Content
	return spec.IncomingCopy{Audience: audience, To: to, SentBy: sentBy, Content: c,
		Origin: spec.CopyOrigin{Source: s.baseURL, ArtifactID: artifactID, Version: c.Version, Author: c.Author, At: kernel.Millis(s.clock.Now())}}
}

// pushFiles copies the version's files to the host, reading them here
// through short-lived signed links.
func (s *Service) pushFiles(ctx context.Context, owner kernel.OwnerID, c Conn, refs []media.FileRef) error {
	if len(refs) == 0 {
		return nil
	}
	srcs := make([]FileSource, 0, len(refs))
	for _, ref := range refs {
		u, err := s.files.DownloadURL(ctx, owner, ref.SHA256)
		if err != nil {
			return err
		}
		srcs = append(srcs, FileSource{Ref: ref, URL: u.URL})
	}
	return s.remote.Upload(ctx, c, srcs)
}

// Copies lists the copies of one artifact you sent (R30).
func (s *Service) Copies(ctx context.Context, owner kernel.OwnerID, artifactID string) (spec.SentCopyList, error) {
	sent, err := s.store.ListSent(ctx, owner, artifactID)
	if err != nil {
		return spec.SentCopyList{}, err
	}
	out := spec.SentCopyList{Copies: make([]spec.SentCopy, 0, len(sent))}
	for i := range sent {
		w, err := s.sentWire(ctx, &sent[i], "")
		if err != nil {
			return spec.SentCopyList{}, err
		}
		out.Copies = append(out.Copies, w)
	}
	return out, nil
}

// UpdateCopy moves a copy to the original's latest version (Update copy, R28).
func (s *Service) UpdateCopy(ctx context.Context, owner kernel.OwnerID, id string) (spec.SentCopy, error) {
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return spec.SentCopy{}, err
	}
	if err := s.update(ctx, sent); err != nil {
		return spec.SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

// update pushes the original's latest version to the copy.
func (s *Service) update(ctx context.Context, sent *Sent) error {
	if sent.Removed() {
		return kernel.Conflict("this copy was removed").WithFix("publish or send a new copy")
	}
	snap, err := s.artifacts.Snapshot(ctx, sent.Owner, sent.ArtifactID)
	if err != nil {
		return err
	}
	if sent.HostID != "" {
		if err := s.updateRemote(ctx, sent, snap); err != nil {
			return err
		}
	}
	now := s.clock.Now()
	sent.Updated(snap.Content.Version, snap.Content.Title, now)
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if sent.CopyID != "" {
			if err := s.replaceHeld(ctx, r, sent, snap, now); err != nil {
				return err
			}
		}
		if err := r.UpdateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, spec.EventCopyChanged, sent.ArtifactID, sent.ID, now)
	})
}

func (s *Service) updateRemote(ctx context.Context, sent *Sent, snap library.Snapshot) error {
	h, err := s.host(ctx, s.store, sent.Owner, sent.HostID)
	if err != nil {
		return err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	if err := s.pushFiles(ctx, sent.Owner, conn, snap.Files); err != nil {
		return err
	}
	_, err = s.remote.Update(ctx, conn, sent.RemoteID, s.incoming(sent.Audience, sent.To, sent.SentBy, sent.ArtifactID, snap))
	return err
}

// replaceHeld updates a copy held here for a person.
func (s *Service) replaceHeld(ctx context.Context, r Repo, sent *Sent, snap library.Snapshot, now time.Time) error {
	c, err := r.GetCopy(ctx, sent.CopyID)
	if err != nil {
		return err
	}
	if err := c.Replace(s.safe(snap.Content), s.incoming("", "", "", sent.ArtifactID, snap).Origin, now); err != nil {
		return err
	}
	return r.UpdateCopy(ctx, c)
}

// SetSync turns Keep in sync on or off for one copy.
func (s *Service) SetSync(ctx context.Context, owner kernel.OwnerID, id string, on bool) (spec.SentCopy, error) {
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return spec.SentCopy{}, err
	}
	sent.SetSync(on)
	sent.UpdatedAt = s.clock.Now()
	if err := s.store.UpdateSent(ctx, sent); err != nil {
		return spec.SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

// RemoveCopy removes a public copy from its host or takes a copy back from
// a person (R27, R38). The original never changes.
func (s *Service) RemoveCopy(ctx context.Context, owner kernel.OwnerID, id string) error {
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return err
	}
	return s.remove(ctx, sent)
}

func (s *Service) remove(ctx context.Context, sent *Sent) error {
	if sent.Removed() {
		return nil
	}
	if sent.HostID != "" {
		if err := s.removeRemote(ctx, sent); err != nil {
			return err
		}
	}
	now := s.clock.Now()
	sent.Remove(now)
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if sent.CopyID != "" {
			c, err := r.GetCopy(ctx, sent.CopyID)
			if err != nil {
				return err
			}
			c.Remove(now)
			if err := r.UpdateCopy(ctx, c); err != nil {
				return err
			}
		}
		if err := r.UpdateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, spec.EventCopyChanged, sent.ArtifactID, sent.ID, now)
	})
}

// removeRemote removes the copy on its host; one the host no longer has
// counts as removed.
func (s *Service) removeRemote(ctx context.Context, sent *Sent) error {
	h, err := s.host(ctx, s.store, sent.Owner, sent.HostID)
	if err != nil {
		return err
	}
	err = s.remote.Remove(ctx, Conn{URL: h.URL, Key: h.Key}, sent.RemoteID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	return err
}

func (s *Service) sent(ctx context.Context, owner kernel.OwnerID, id string) (*Sent, error) {
	sent, err := s.store.GetSent(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("copy %s not found", id)
	}
	return sent, err
}

// sentWire is a sent copy with how far behind it is and what its
// recipient lets the sender see.
func (s *Service) sentWire(ctx context.Context, sent *Sent, host string) (spec.SentCopy, error) {
	latest, err := s.artifacts.LatestVersion(ctx, sent.Owner, sent.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		latest = sent.Version // the original is gone; the copy stays (R27)
	} else if err != nil {
		return spec.SentCopy{}, err
	}
	if host == "" && sent.HostID != "" {
		h, err := s.store.GetShareHost(ctx, sent.Owner, sent.HostID)
		switch {
		case err == nil:
			host = h.Name
		case !kernel.Is(err, kernel.KindNotFound): // a host you removed leaves its copies nameless
			return spec.SentCopy{}, err
		}
	}
	seen, err := s.seen(ctx, sent)
	if err != nil {
		return spec.SentCopy{}, err
	}
	return sent.Wire(host, latest, seen), nil
}
