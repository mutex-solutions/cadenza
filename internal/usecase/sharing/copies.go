package sharing

import (
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Copies lists the copies of one artifact you sent.
func (s *Service) Copies(ctx context.Context, owner kernel.OwnerID, artifactID string) (SentCopyList, error) {
	sent, err := s.d.Store.ListSent(ctx, owner, artifactID)
	if err != nil {
		return SentCopyList{}, err
	}
	out := SentCopyList{Copies: make([]SentCopy, 0, len(sent))}
	for i := range sent {
		w, err := s.sentWire(ctx, &sent[i], "")
		if err != nil {
			return SentCopyList{}, err
		}
		out.Copies = append(out.Copies, w)
	}
	return out, nil
}

// UpdateCopy moves a copy to the original's latest version (Update copy).
func (s *Service) UpdateCopy(ctx context.Context, owner kernel.OwnerID, id string) (SentCopy, error) {
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.update(ctx, sent); err != nil {
		return SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

func (s *Service) update(ctx context.Context, sent *sharingdomain.Sent) error {
	if sent.Removed() {
		return kernel.Conflict("this copy was removed").WithFix("publish or send a new copy")
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, sent.Owner, sent.ArtifactID, 0)
	if err != nil {
		return err
	}
	if sent.HostID != "" {
		if err := s.updateRemote(ctx, sent, snap); err != nil {
			return err
		}
	}
	now := s.d.Clock.Now()
	sent.Updated(snap.Version, snap.Title, now)
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if sent.CopyID != "" {
			if err := s.replaceHeld(ctx, r, sent, snap, now); err != nil {
				return err
			}
		}
		if err := r.UpdateSent(ctx, sent); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, now)
	})
}

func (s *Service) updateRemote(ctx context.Context, sent *sharingdomain.Sent, snap library.Snapshot) error {
	h, err := s.host(ctx, s.d.Store, sent.Owner, sent.HostID)
	if err != nil {
		return err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	if err := s.pushFiles(ctx, sent.Owner, conn, snap.Files); err != nil {
		return err
	}
	_, err = s.remote(conn).Update(ctx, conn, sent.RemoteID, s.incoming(sent.Audience, sent.To, sent.SentBy, sent.ArtifactID, snap))
	return err
}

func (s *Service) replaceHeld(ctx context.Context, r Repo, sent *sharingdomain.Sent, snap library.Snapshot, now time.Time) error {
	c, err := r.GetCopy(ctx, sent.CopyID)
	if err != nil {
		return err
	}
	if err := c.Replace(s.safe(contentOf(snap)), s.incoming("", "", "", sent.ArtifactID, snap).Origin, now); err != nil {
		return err
	}
	return r.UpdateCopy(ctx, c)
}

// SetSync turns Keep up to date on or off for one copy. Turning it on for a
// copy frozen at an older version updates the copy to the latest version
// first, so the next sync never surprises by replacing the chosen round.
func (s *Service) SetSync(ctx context.Context, owner kernel.OwnerID, id string, on bool) (SentCopy, error) {
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return SentCopy{}, err
	}
	if on && !sent.Removed() {
		latest, err := s.latestVersion(ctx, sent.Owner, sent.ArtifactID, sent.Version)
		if err != nil {
			return SentCopy{}, err
		}
		if latest > sent.Version {
			if err := s.update(ctx, sent); err != nil {
				return SentCopy{}, err
			}
		}
	}
	sent.SetSync(on)
	sent.UpdatedAt = s.d.Clock.Now()
	if err := s.d.Store.SetSentSync(ctx, owner, sent.ID, sent.Sync, sent.UpdatedAt); err != nil {
		return SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

// RemoveCopy removes a public copy from its host or takes a copy back from
// a person. The original never changes.
func (s *Service) RemoveCopy(ctx context.Context, owner kernel.OwnerID, id string) error {
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return err
	}
	return s.remove(ctx, sent)
}

func (s *Service) remove(ctx context.Context, sent *sharingdomain.Sent) error {
	if sent.Removed() {
		return nil
	}
	if sent.HostID != "" {
		if err := s.removeRemote(ctx, sent); err != nil {
			return err
		}
	}
	now := s.d.Clock.Now()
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
		if err := s.tellTakenBack(ctx, r, rec, sent, now); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, now)
	})
}

// tellTakenBack lets a person on this server know a copy they had in
// Shared with you was taken back ("Mai Tran took back …"); a
// pending request just disappears, as it was never theirs to see.
func (s *Service) tellTakenBack(ctx context.Context, r Repo, rec *recorder, sent *sharingdomain.Sent, now time.Time) error {
	if sent.Recipient == "" || sent.CopyID == "" {
		return nil
	}
	got, err := r.GetRecipient(ctx, sent.CopyID, sent.Recipient)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if got.State != sharingdomain.ShareAccepted {
		return nil
	}
	return rec.add(ctx, sent.Recipient, sharingdomain.EventCopyTakenBack, "", sent.CopyID, now)
}

// removeRemote removes the copy on its host; one the host no longer has
// counts as removed. A source that was removed here, or that stopped taking
// this server's key, can't be asked: a page this server holds is taken down
// directly, and any other is only forgotten here, since the account that
// holds it removes it on the page itself.
func (s *Service) removeRemote(ctx context.Context, sent *sharingdomain.Sent) error {
	h, err := s.d.Store.GetShareHost(ctx, sent.Owner, sent.HostID)
	if kernel.Is(err, kernel.KindNotFound) {
		return s.removeHeldHere(ctx, sent)
	}
	if err != nil {
		return err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	err = s.remote(conn).Remove(ctx, conn, sent.RemoteID)
	var refused *KeyRefused
	switch {
	case kernel.Is(err, kernel.KindNotFound):
		return nil
	case kernel.Is(err, kernel.KindUnauthorized), errors.As(err, &refused):
		return s.removeHeldHere(ctx, sent)
	}
	return err
}

// removeHeldHere takes down the public page of a sent copy when this server
// holds it for the same account; a page held elsewhere is left alone.
func (s *Service) removeHeldHere(ctx context.Context, sent *sharingdomain.Sent) error {
	c, err := s.d.Store.GetCopy(ctx, sent.RemoteID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if c.Owner != sent.Owner || c.Audience != sharingdomain.AudiencePublic || c.Removed() {
		return nil
	}
	c.Remove(s.d.Clock.Now())
	return s.d.Store.UpdateCopy(ctx, c)
}

func (s *Service) sent(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Sent, error) {
	sent, err := s.d.Store.GetSent(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("copy %s not found", id)
	}
	return sent, err
}

// latestVersion is the artifact's latest published version, or fallback
// when the original is gone: the copy stays.
func (s *Service) latestVersion(ctx context.Context, owner kernel.OwnerID, artifactID string, fallback int) (int, error) {
	latest, err := s.d.Artifacts.LatestVersion(ctx, owner, artifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return fallback, nil
	}
	return latest, err
}

// sentWire is a sent copy with how far behind it is and what its
// recipient lets the sender see.
func (s *Service) sentWire(ctx context.Context, sent *sharingdomain.Sent, host string) (SentCopy, error) {
	latest, err := s.latestVersion(ctx, sent.Owner, sent.ArtifactID, sent.Version)
	if err != nil {
		return SentCopy{}, err
	}
	if host == "" && sent.HostID != "" {
		h, err := s.d.Store.GetShareHost(ctx, sent.Owner, sent.HostID)
		switch {
		case err == nil:
			host = h.Name
		case !kernel.Is(err, kernel.KindNotFound): // a host you removed leaves its copies nameless
			return SentCopy{}, err
		}
	}
	seen, err := s.seen(ctx, sent)
	if err != nil {
		return SentCopy{}, err
	}
	return s.takenDown(sentView(sent, host, latest, seen)), nil
}
