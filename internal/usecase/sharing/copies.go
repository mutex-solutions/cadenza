package sharing

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Copies lists the copies of one artifact you sent. Of one that was taken
// down its source is asked again.
func (s *Service) Copies(ctx context.Context, owner kernel.OwnerID, artifactID string) (SentCopyList, error) {
	sent, err := s.d.Store.ListSent(ctx, owner, artifactID)
	if err != nil {
		return SentCopyList{}, err
	}
	s.askRestored(ctx, sent)
	out, err := s.sentWires(ctx, sent)
	if err != nil {
		return SentCopyList{}, err
	}
	out.Left, err = s.sendsLeft(ctx, owner)
	return out, err
}

// UpdateCopy moves a copy to the original's latest version (Update copy).
func (s *Service) UpdateCopy(ctx context.Context, owner kernel.OwnerID, id string) (SentCopy, error) {
	ctx, endAction := s.action(ctx, owner)
	defer endAction()
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return SentCopy{}, err
	}
	if err := s.update(ctx, sent, 0, library.ByPerson(owner)); err != nil {
		return SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

// update moves a copy to a version of its original, 0 for what is written now,
// as the owner may. The trace says that by did it.
func (s *Service) update(ctx context.Context, sent *sharingdomain.Sent, version int, by library.TraceActor) error {
	if sent.Removed() {
		return errCopyRemoved()
	}
	if sent.Unfinished() {
		return errUnconfirmed()
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, sent.Owner, sent.ArtifactID, version)
	if err != nil {
		return err
	}
	return s.updateTo(ctx, sent, snap, by)
}

// updateTo moves a copy to snap, for by. Nothing new goes out of an artifact an
// admin took down.
func (s *Service) updateTo(ctx context.Context, sent *sharingdomain.Sent, snap library.Snapshot, by library.TraceActor) error {
	if err := notDown(ctx, s.d.Store, sent.Owner, sent.ArtifactID); err != nil {
		return err
	}
	if sent.HostID != "" {
		if err := s.updateRemote(ctx, sent, snap, by.Kind == librarydomain.ActorServer); err != nil {
			return err
		}
	}
	now, was := s.d.Clock.Now(), sent.Version
	sent.Updated(snap.Version, snap.Title, now)
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if sent.CopyID != "" {
			if err := s.replaceHeld(ctx, r, sent, snap, now); err != nil {
				return err
			}
		}
		if err := r.UpdateSent(ctx, sent); err != nil {
			return err
		}
		if sent.Version != was {
			if err := traceSent(ctx, r, sent, sentAct{updatedOf(sent), by}, now); err != nil {
				return err
			}
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, now)
	})
	if kernel.Is(err, kernel.KindNotFound) {
		return errCopyRemoved() // while its files were checked
	}
	return err
}

func errCopyRemoved() error {
	return kernel.Conflict("this copy was removed").WithFix("publish or send a new copy")
}

// updateRemote sends snap to the copy's host. An automatic update has a
// deadline (autoCopyTime); one a person starts takes as long as bytes move.
func (s *Service) updateRemote(ctx context.Context, sent *sharingdomain.Sent, snap library.Snapshot, automatic bool) error {
	h, err := s.host(ctx, s.d.Store, sent.Owner, sent.HostID)
	if err != nil {
		return err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	files, err := s.filesFor(ctx, sent.Owner, conn, &snap)
	if err != nil {
		return err
	}
	sending := ctx
	if automatic {
		var cancel context.CancelFunc
		sending, cancel = context.WithTimeout(ctx, autoCopyTime(files))
		defer cancel()
	}
	keepsIDs, err := s.uploadFiles(sending, conn, files)
	if err != nil {
		return err
	}
	look := s.looks.start(sent.ID)
	defer look.end()
	out, err := s.remote(conn).Update(sending, conn, sent.RemoteID, s.incoming(sent.Audience, sent.To, sent.ArtifactID, snap))
	if err != nil {
		return err
	}
	sent.Renamed(out.To)
	if out.State == sharingdomain.CopyTakenDown {
		s.learnTakenDown(ctx, sent, look, true)
		return nil
	}
	if !sent.TakenDown {
		return nil
	}
	// "sent" for a copy known to be down counts for a public page on a source
	// that keeps ids: both came with v0.3.5, and sources before it say "sent"
	// either way, as v0.3.5 does for a person's copy. What the page says, asked
	// later, counts more.
	s.askPage(ctx, sent)
	if keepsIDs && sent.Audience == sharingdomain.AudiencePublic {
		s.learnTakenDown(ctx, sent, look, false)
	}
	return nil
}

func (s *Service) replaceHeld(ctx context.Context, r Repo, sent *sharingdomain.Sent, snap library.Snapshot, now time.Time) error {
	c, err := r.GetCopy(ctx, sent.CopyID)
	if err != nil {
		return err
	}
	if err := c.Replace(s.safe(contentOf(snap), snap.Lines), s.incoming("", "", sent.ArtifactID, snap).Origin, now); err != nil {
		return err
	}
	if err := keepFiles(ctx, r, c); err != nil {
		return err
	}
	return r.UpdateCopy(ctx, c)
}

// SetSync turns Keep up to date on or off for one copy. Turning it on for a
// copy frozen at an older version updates the copy to the latest version
// first, so the next sync never surprises by replacing the chosen round.
func (s *Service) SetSync(ctx context.Context, owner kernel.OwnerID, id string, on bool) (SentCopy, error) {
	ctx, endAction := s.action(ctx, owner)
	defer endAction()
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return SentCopy{}, err
	}
	if sent.Unfinished() {
		return SentCopy{}, errUnconfirmed()
	}
	if on && sent.Audience == sharingdomain.AudienceLink {
		return SentCopy{}, kernel.Invalid("a copy by link stays at its version").WithFix("choose Update copy when you want them to have a newer one")
	}
	if on && !sent.Removed() {
		latest, err := s.latestVersion(ctx, sent.Owner, sent.ArtifactID, sent.Version)
		if err != nil {
			return SentCopy{}, err
		}
		if latest > sent.Version {
			if err := s.update(ctx, sent, 0, library.ByPerson(owner)); err != nil {
				return SentCopy{}, err
			}
		}
	}
	was, paused := sent.Sync, sent.SyncPaused
	sent.SetSync(on)
	sent.UpdatedAt = s.d.Clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := mayResume(ctx, r, sent, paused); err != nil {
			return err
		}
		if err := r.SetSentSync(ctx, owner, sent.ID, sent.Sync, sent.UpdatedAt); err != nil {
			return err
		}
		if sent.Sync != was {
			if err := traceSent(ctx, r, sent, sentAct{syncOf(sent), library.ByPerson(owner)}, sent.UpdatedAt); err != nil {
				return err
			}
		}
		// Whoever is about to let an agent edit hears that its versions go out by themselves, or no longer do.
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, sent.UpdatedAt)
	})
	if err != nil {
		return SentCopy{}, err
	}
	return s.sentWire(ctx, sent, "")
}

// RemoveCopy removes a public copy from its host or takes a copy back from
// a person. The original never changes.
func (s *Service) RemoveCopy(ctx context.Context, owner kernel.OwnerID, id string) error {
	ctx, endAction := s.closingAction(ctx, owner)
	defer endAction()
	sent, err := s.sent(ctx, owner, id)
	if err != nil {
		return err
	}
	return s.remove(ctx, sent, library.ByPerson(owner))
}

// remove takes a page or a copy back, for by.
func (s *Service) remove(ctx context.Context, sent *sharingdomain.Sent, by library.TraceActor) error {
	if sent.Unfinished() {
		release, err := s.claimCopy(sent)
		if err != nil {
			return err
		}
		defer release()
		// Its answer may have arrived since it was read, or its source refused it.
		now, err := s.d.Store.GetSent(ctx, sent.Owner, sent.ID)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		*sent = *now
	}
	if sent.Removed() {
		return nil
	}
	if sent.HostID != "" {
		if err := s.removeRemote(ctx, sent); err != nil {
			return err
		}
		// The remote removal can't be rolled back if the request goes away.
		ctx = context.WithoutCancel(ctx)
	}
	now := s.d.Clock.Now()
	sent.Remove(now)
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := withdrawSentTo(ctx, r, sent); err != nil {
			return err
		}
		if sent.CopyID != "" {
			c, err := r.GetCopy(ctx, sent.CopyID)
			if err != nil {
				return err
			}
			if err := s.takeBack(ctx, r, rec, c, now); err != nil {
				return err
			}
		}
		return removeSent(ctx, r, rec, sent, by, now)
	})
}

// withdrawSentTo has agents ask again before they invite the person here whose
// copy was taken back. Of a copy to an address nothing changes: it would tell
// the owner whose address that is.
func withdrawSentTo(ctx context.Context, r Repo, sent *sharingdomain.Sent) error {
	if sent.HostID != "" || sent.Recipient == "" || sharingdomain.ByEmail(sent.To) {
		return nil
	}
	if err := r.LockOwner(ctx, sent.Owner); err != nil {
		return err
	}
	return r.WithdrawMention(ctx, sent.Owner, sent.Recipient)
}

func removeSent(ctx context.Context, r Repo, rec *recorder, sent *sharingdomain.Sent, by library.TraceActor, now time.Time) error {
	if err := r.RemoveSent(ctx, sent.Owner, sent.ID, now); err != nil {
		return err
	}
	if err := traceSent(ctx, r, sent, sentAct{removedOf(sent), by}, now); err != nil {
		return err
	}
	return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, now)
}

// removeRemote removes the copy on its host. A source that was removed here,
// that stopped taking this server's key or that doesn't know the copy from
// this server can't take the page down: see removeWithoutHost.
func (s *Service) removeRemote(ctx context.Context, sent *sharingdomain.Sent) error {
	h, err := s.d.Store.GetShareHost(ctx, sent.Owner, sent.HostID)
	if kernel.Is(err, kernel.KindNotFound) {
		return s.removeWithoutHost(ctx, sent, nameOfCopySource(sent, nil))
	}
	if err != nil {
		return err
	}
	conn := Conn{URL: h.URL, Key: h.Key}
	// A copy never confirmed goes by the id this server gave it: its source
	// removes it if it arrived, and says so either way.
	err = s.remote(conn).Remove(ctx, conn, cmp.Or(sent.RemoteID, sent.ID))
	var refused *KeyRefused
	if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindUnauthorized) || errors.As(err, &refused) {
		fallback := s.removeWithoutHost(ctx, sent, h.Name)
		if problem, ok := errors.AsType[*kernel.Error](fallback); ok {
			withCause := *problem
			withCause.Err = errors.Join(problem.Err, err)
			return &withCause
		}
		return fallback
	}
	return err
}

// removeWithoutHost ends a sent copy its source won't remove for this
// server: a copy this server holds is taken down directly, and one whose
// link no longer works is gone already. Any other is an error, so the copy
// stays listed and can be tried again: nobody is told a page is gone while
// people can still open it.
func (s *Service) removeWithoutHost(ctx context.Context, sent *sharingdomain.Sent, source string) error {
	if sent.RemoteID == "" {
		return errUnconfirmedLeft(source)
	}
	held, err := s.removeHeldHere(ctx, sent)
	if held || err != nil {
		return err
	}
	switch s.askPage(ctx, sent) {
	case LinkGone:
		return nil
	case LinkHidden:
		return kernel.Conflict("the copy was not removed: the account on %s that holds it is suspended. Nobody can open it now, but it comes back when the suspension ends", source).
			WithFix("keep it listed; when %s works again, remove it there or connect %s again and remove it here", sent.Link, source)
	case LinkShut:
		return kernel.Conflict("the page was not removed: %s no longer takes calls from this server. The page is switched off or ended, but it is still there", source).
			WithFix("open %s signed in to the account that holds it, press Unpublish, then remove the link here again", sent.Link)
	case LinkTakenDown:
		return kernel.Conflict("the copy was not removed: an admin of %s took it down after a report. Nobody can open it now, but they can restore it", source).
			WithFix("keep it listed; if %s works again, try to remove it again", sent.Link)
	}
	if sent.Audience == sharingdomain.AudiencePublic {
		return kernel.Conflict("the link was not removed: this server can't take the page down on %s any more, so it may still be public", source).
			WithFix("open %s signed in to the account that holds it, press Unpublish, then remove the link here again", sent.Link)
	}
	return kernel.Conflict("the copy was not removed: this server can't take it back from %s any more, so it may still be readable", source).
		WithFix("ask an admin of that source to remove %s, then remove the copy here again", sent.Link)
}

// linkState is what the copy's link answers; one that can't be checked is
// not known to be gone.
func (s *Service) linkState(ctx context.Context, sent *sharingdomain.Sent) LinkState {
	if sent.Audience == sharingdomain.AudienceLink {
		return s.copyLinkState(ctx, sent)
	}
	if s.d.LinkChecker == nil || sent.Link == "" {
		return LinkUnknown
	}
	state, err := s.d.LinkChecker.CheckLink(ctx, sent.Link, sent.RemoteID)
	if err != nil {
		s.log.WarnContext(ctx, "a copy's link could not be checked", "copy", sent.ID, "error", err)
		return LinkUnknown
	}
	return state
}

// removeHeldHere takes down a sent copy this server holds for the same
// account, and reports whether it holds it.
func (s *Service) removeHeldHere(ctx context.Context, sent *sharingdomain.Sent) (bool, error) {
	c, err := s.d.Store.GetCopy(ctx, sent.RemoteID)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && c.Owner != sent.Owner {
		return false, nil
	}
	if err != nil || c.Removed() {
		return true, err
	}
	return true, s.tx(ctx, func(r Repo, rec *recorder) error {
		return s.takeBack(ctx, r, rec, c, s.d.Clock.Now())
	})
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

// toNow is whom a copy went to: by handle, the one they have now.
func (s *Service) toNow(ctx context.Context, sent *sharingdomain.Sent) (string, error) {
	switch {
	case sent.Audience == sharingdomain.AudiencePerson && sent.To == "":
		return "Deleted account", nil // its handle went with it
	case sent.Recipient == "" || sharingdomain.ByEmail(sent.To):
		return sent.To, nil
	}
	now, err := s.handleFor(ctx, sent.Owner, sent.Recipient)
	return cmp.Or(now, sent.To), err
}

// handleFor is person's @handle as viewer may know it, "" when they have none.
func (s *Service) handleFor(ctx context.Context, viewer, person kernel.OwnerID) (string, error) {
	p, err := s.profileFor(ctx, viewer, person)
	if err != nil || p.Handle == "" {
		return "", err
	}
	return "@" + p.Handle, nil
}

// profileFor is person's profile as viewer may know it (Blockers).
func (s *Service) profileFor(ctx context.Context, viewer, person kernel.OwnerID) (sharingdomain.Profile, error) {
	p, err := s.d.Store.GetProfile(ctx, person)
	if err != nil {
		return p, err
	}
	blockers, err := s.d.Store.Blockers(ctx, viewer)
	if b, ok := blockers[person]; ok {
		p = b.Known(p)
	}
	return p, err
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
	v := sentView(sent, host, latest, seen)
	if v.To, err = s.toNow(ctx, sent); err != nil {
		return SentCopy{}, err
	}
	v.Ended = sent.Page.Ended(s.d.Clock.Now())
	if sent.Sync == sharingdomain.SyncAuto && !sent.Removed() {
		if err := s.addWait(ctx, sent, &v); err != nil {
			return SentCopy{}, err
		}
	}
	return s.downHere(ctx, sent, v)
}

// addWait says until when a copy kept up to date waits for a quiet moment.
func (s *Service) addWait(ctx context.Context, sent *sharingdomain.Sent, v *SentCopy) error {
	st, err := s.d.Artifacts.NoteState(ctx, sent.Owner, sent.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if until := waitsUntil(st); (v.Behind > 0 || st.Dirty) && s.d.Clock.Now().Before(until) {
		v.WaitsUntil = kernel.Millis(until)
	}
	return nil
}
