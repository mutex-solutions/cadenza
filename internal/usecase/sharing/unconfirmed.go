package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A copy whose answer was lost. The source may hold a copy this server knows
// nothing of: a public page, or a copy a person already has. So this server
// makes the copy's id, records the copy before it asks, and sends the id
// along; a source that keeps ids answers a repeated id with the copy it has.
// Until an answer arrives the copy is listed as not confirmed, and sending
// it again or removing it settles it. A source that keeps no ids (an older
// server) is asked as before.

// claimCopy keeps one call at a time making, or removing before it was
// confirmed, the copy of an artifact for one place. Two at once would make
// two copies, or overwrite each other's version; and a source asked to remove
// a copy it is about to get would answer that nothing is there. release ends it.
func (s *Service) claimCopy(x *sharingdomain.Sent) (release func(), err error) {
	claim := strings.Join([]string{"copy", string(x.Owner), x.ArtifactID, x.HostID, x.Audience, sharingdomain.Address(x.To)}, " ")
	if s.claim(claim) {
		return func() { s.unclaim(claim) }, nil
	}
	busy := kernel.Conflict("a link to this is being made there right now")
	if x.Audience == sharingdomain.AudiencePerson {
		busy = kernel.Conflict("a copy for %s is being sent right now", strings.TrimSpace(x.To))
	}
	return nil, busy.WithFix("wait a moment, then look at the list")
}

// createOn makes sent's copy on h and records it.
func (s *Service) createOn(ctx context.Context, h *sharingdomain.Host, sent *sharingdomain.Sent, in IncomingCopy, keepsIDs, ownWork bool) (IncomingCopyOutput, error) {
	conn := Conn{URL: h.URL, Key: h.Key}
	if !keepsIDs {
		out, err := s.remote(conn).Create(ctx, conn, in)
		if err != nil {
			return out, err
		}
		sent.RemoteID, sent.Link = out.ID, out.Link
		sent.Renamed(out.To)
		ctx, cancel := outlast(ctx, recordTime)
		defer cancel()
		return out, s.keepSent(ctx, sent, h.Name, ownWork)
	}
	fresh, err := s.begin(ctx, h, sent, ownWork)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	// The copy is recorded: its answer counts even if the request goes away.
	ctx = context.WithoutCancel(ctx)
	in.ID = sent.ID
	out, err := s.remote(conn).Create(ctx, conn, in)
	ctx, cancel := outlast(ctx, recordTime)
	defer cancel()
	if !fresh && sent.Audience != sharingdomain.AudiencePerson && kernel.Is(err, kernel.KindNotFound) {
		// The page arrived the first time and was removed there, for good: a new one gets a new id.
		now := s.d.Clock.Now()
		if err := s.d.Store.RemoveSent(ctx, sent.Owner, sent.ID, now); err != nil {
			return IncomingCopyOutput{}, err
		}
		sent.ID, sent.CreatedAt = nextCopyID(sent.ID), now
		return s.createOn(ctx, h, sent, in, keepsIDs, ownWork)
	}
	if err != nil {
		// The source answered and refused: a copy first asked for now isn't there.
		if fresh && !kernel.Is(err, kernel.KindUnavailable) {
			if dropErr := s.d.Store.DropUnfinishedSent(ctx, sent.Owner, sent.ID); dropErr != nil {
				s.log.WarnContext(ctx, "forgetting a copy its source refused", "copy", sent.ID, "error", dropErr)
			}
			return out, err
		}
		// No answer: the apps now list it as not confirmed.
		told := s.tx(ctx, func(_ Repo, rec *recorder) error {
			return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, s.d.Clock.Now())
		})
		if told != nil {
			s.log.WarnContext(ctx, "telling the apps of a copy that was not confirmed", "copy", sent.ID, "error", told)
		}
		return out, err
	}
	sent.Renamed(out.To)
	sent.RemoteID, sent.Link, sent.TakenDown = out.ID, out.Link, out.State == sharingdomain.CopyTakenDown
	return out, s.finish(ctx, sent, h.Name, ownWork)
}

// begin records sent before its source is asked, and reports whether it is
// new. A copy of the same artifact for the same place and name that was never
// confirmed is taken up again instead, whoever sent it: the source may hold
// it already. A page whose press has an id (Pressed) goes on only with its
// own: another press makes another page.
func (s *Service) begin(ctx context.Context, h *sharingdomain.Host, sent *sharingdomain.Sent, ownWork bool) (fresh bool, err error) {
	err = s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.LockOwner(ctx, sent.Owner); err != nil {
			return err
		}
		// Only the key a copy was asked for with can finish or remove it (SetHost).
		if _, err := s.host(ctx, r, sent.Owner, h.ID); kernel.Is(err, kernel.KindNotFound) && s.replacedBy(sent.Owner, h.ID) != "" {
			return kernel.Conflict("%s was connected again meanwhile", h.Name).WithFix("share it again")
		} else if err != nil {
			return err
		}
		if published, err := r.HoldPublished(ctx, sent.Owner, sent.ArtifactID); err != nil {
			return err
		} else if ownWork && !published {
			return errTakenFromAgents()
		}
		if err := notDown(ctx, r, sent.Owner, sent.ArtifactID); err != nil {
			return err
		}
		if err := bornPaused(ctx, r, sent, s.d.Clock.Now()); err != nil {
			return err
		}
		active, err := r.ListActiveSent(ctx, sent.Owner, sent.ArtifactID)
		if err != nil {
			return err
		}
		for i := range active {
			x := &active[i]
			if goesOn(sent, x) {
				return takeUp(ctx, r, x, sent, ownWork)
			}
		}
		fresh = true
		return r.CreateSent(ctx, sent)
	})
	return fresh, err
}

// goesOn reports whether making sent goes on with x, which was never confirmed.
func goesOn(sent, x *sharingdomain.Sent) bool {
	return x.Unfinished() && x.HostID == sent.HostID && x.Audience == sent.Audience &&
		sharingdomain.Address(x.To) == sharingdomain.Address(sent.To) && x.Name == sent.Name &&
		(!sent.Pressed || x.ID == sent.ID)
}

// takeUp makes sent go on with x, which was never confirmed, and keeps that it
// did: this send asked again finds x. It is the owner's if either time was; an
// agent sharing its own work (ownWork) then leaves Keep up to date as the
// owner chose it.
func takeUp(ctx context.Context, r Repo, x, sent *sharingdomain.Sent, ownWork bool) error {
	if sent.ID != x.ID {
		if err := r.SendTookUp(ctx, sent.Owner, sent.ID, x.ID); err != nil {
			return err
		}
	}
	sent.ID, sent.CreatedAt = x.ID, x.CreatedAt
	if x.SentBy == "" {
		sent.SentBy = ""
		if ownWork {
			sent.Sync = x.Sync
		}
	}
	return nil
}

// finish records the source's answer; ownWork also tells the owner that an
// agent published it. A copy removed while it was made (its original was
// deleted with its copies), or whose original an admin took down meanwhile, is
// removed on the source too. So is an agent's when the owner unpublished the
// original meanwhile.
func (s *Service) finish(ctx context.Context, sent *sharingdomain.Sent, source string, ownWork bool) error {
	sent.UpdatedAt = s.d.Clock.Now()
	down := false
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := pausedMeanwhile(ctx, r, sent); err != nil {
			return err
		}
		var err error
		down, err = closedMeanwhile(ctx, r, sent, ownWork)
		switch {
		case down:
			return r.RemoveSent(ctx, sent.Owner, sent.ID, sent.UpdatedAt)
		case err != nil && !kernel.Is(err, kernel.KindNotFound):
			return err
		}
		if err := r.FinishSent(ctx, sent); err != nil {
			return err
		}
		if ownWork {
			if err := rec.add(ctx, sent.Owner, eventlogdomain.EventCopyPublished, sent.ArtifactID, sent.ID, sent.UpdatedAt); err != nil {
				return err
			}
		}
		if err := traceSent(ctx, r, sent, madeOf(sent), sent.UpdatedAt); err != nil {
			return err
		}
		return rec.add(ctx, sent.Owner, sharingdomain.EventCopyChanged, sent.ArtifactID, sent.ID, sent.UpdatedAt)
	})
	if !kernel.Is(err, kernel.KindNotFound) && (err != nil || !down) {
		return err
	}
	if err := s.removeRemote(ctx, sent); err != nil {
		s.log.WarnContext(ctx, "removing a copy that was removed here while it was made", "copy", sent.ID, "error", err)
		return kernel.Conflict("the copy was removed while it was made, and the copy on %s could not be removed", source).
			WithFix("ask an admin of %s to remove %s", source, sent.Link)
	}
	return kernel.NotFound("the copy was removed while it was made")
}

// closedMeanwhile reports whether an admin took sent's original down, or for an
// agent's own page (ownWork) whether the owner unpublished it.
func closedMeanwhile(ctx context.Context, r Repo, sent *sharingdomain.Sent, ownWork bool) (bool, error) {
	down, err := r.ArtifactDown(ctx, sent.Owner, sent.ArtifactID)
	if err != nil || down || !ownWork {
		return down, err
	}
	published, err := r.HoldPublished(ctx, sent.Owner, sent.ArtifactID)
	return err == nil && !published, err
}

// errTakenFromAgents refuses an agent's new page of what the owner unpublished
// since the agent opened it.
func errTakenFromAgents() error {
	return kernel.NotFound("your human unpublished this meanwhile").WithFix("go on without sharing it")
}

// nextCopyID is the id of the copy made after the one with this id was
// removed: its source never takes a removed one again.
func nextCopyID(id string) string { return kernel.DerivedID("sc", id) }

// settledOn refuses another key for h, whose id is old, while a copy on it was not confirmed:
// its source finds that copy only under the key it was asked for with, and
// would answer the new one that nothing is there.
func settledOn(ctx context.Context, r Repo, old string, h *sharingdomain.Host) error {
	sent, err := r.ListActiveSent(ctx, h.Owner, "")
	if err != nil {
		return err
	}
	for i := range sent {
		if sent[i].HostID == old && sent[i].Unfinished() {
			return kernel.Conflict("the copy of %q on %s was not confirmed, and only the present connection can settle it", sent[i].Title, h.Name).
				WithFix("share it again or remove it first, or add %s as a new source instead", h.Name)
		}
	}
	return nil
}

// errUnconfirmed refuses to change a copy that was never confirmed.
func errUnconfirmed() error {
	return kernel.Conflict("this copy was not confirmed: its source did not answer when it was sent").
		WithFix("share it again to finish it, or remove it")
}

// errUnconfirmedLeft is a copy that was never confirmed, on a source that
// can no longer say whether it holds it.
func errUnconfirmedLeft(source string) error {
	return kernel.Conflict("the copy was not removed: %s never confirmed it and can't be asked any more, so it may be there", source).
		WithFix("connect %s again from the same account and ask its admin to check, or delete only the artifact", source)
}

// heldID is the id a source gives the copy a sender asked for under
// senderID with key k: the same for every repeat, and no other key's.
func heldID(k *sharingdomain.HostKey, senderID string) string {
	return kernel.DerivedID("c", k.ID+"/"+senderID)
}
