package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Agents publish what they can open, without asking, to a source that lets
// them. The owner hears of each link and finds it in AgentLinks.

// publishUnasked makes the public link req describes, or answers with the one
// that is there. A no the owner gave for the same place still stands. Open
// requests for the place are closed: their question is settled.
func (s *Service) publishUnasked(ctx context.Context, h *sharingdomain.Host, snap library.Snapshot, req *sharingdomain.PublishRequest) (AgentShareOutput, error) {
	done, ok := s.claimPlace(req)
	if !ok {
		return AgentShareOutput{}, kernel.Conflict("this is being published there right now").WithFix("share it again in a moment to get the link")
	}
	defer done()
	if err := s.notRefused(ctx, req); err != nil {
		return AgentShareOutput{}, err
	}
	sent, err := s.agentLink(ctx, h.ID, req, snap)
	if err != nil {
		return AgentShareOutput{}, err
	}
	out := AgentShareOutput{Status: sharingdomain.SharePublished}
	if sent != nil {
		out.Link, out.Sync = sent.Link, sent.Sync == sharingdomain.SyncAuto
		out.Note = pausedNote(req.Sync, sent.SyncPaused)
		if out.Note == "" && req.Sync && !out.Sync {
			out.Note = "the link is not kept up to date: only your human can turn that on for it, in Share"
		}
		return out, s.closeRequests(ctx, req)
	}
	release, err := s.reserveLink(ctx, req.Owner, req.MachineID)
	if err != nil {
		return AgentShareOutput{}, err
	}
	defer release()
	c, err := s.publish(ctx, h, outgoing{owner: req.Owner, artifactID: req.ArtifactID, snap: snap, sync: req.Sync,
		sentBy: accessdomain.AgentLabel(req.Agent), machineID: req.MachineID, unasked: true})
	if err != nil {
		return AgentShareOutput{}, err
	}
	// A page whose first answer was lost is taken up again, and may be down by now.
	if c.State == sharingdomain.CopyTakenDown {
		return AgentShareOutput{}, errTakenDown()
	}
	out.Link, out.Sync, out.Note = c.Link, c.Sync == sharingdomain.SyncAuto, pausedNote(req.Sync, c.SyncPaused)
	return out, s.closeRequests(ctx, req)
}

// claimPlace keeps the public link of an artifact on a source for one caller:
// an agent publishing it, or the owner's answer to a request about it. So
// neither misses what the other just did. False while another has it.
func (s *Service) claimPlace(req *sharingdomain.PublishRequest) (done func(), ok bool) {
	key := "link " + req.ArtifactID + " " + req.HostID
	return func() { s.unclaim(key) }, s.claim(key)
}

// notRefused is an error if the owner's newest answer about the place was no.
func (s *Service) notRefused(ctx context.Context, req *sharingdomain.PublishRequest) error {
	earlier, err := samePlace(ctx, s.d.Store, req)
	if err == nil && sharingdomain.RefusedLast(earlier) {
		return errSaidNo()
	}
	return err
}

// errSwitchedOff refuses a new link in place of an agent's that the owner
// switched off or let end: the owner decided who can open this there.
func errSwitchedOff() error {
	return kernel.Forbidden("your human switched off the link to this, or it ended").
		WithFix("don't share it again; ask them to switch it on in Share")
}

func errSaidNo() error {
	return kernel.Forbidden("your human said no to sharing this there").
		WithFix("don't ask again; they can share it themselves in the app")
}

// agentLink is the public link already on the host that is what req asks
// for, nil if there is none. A link an agent made is brought up to snap, the
// version the agent opened, and kept up to date if req asks for that and the
// owner did not choose otherwise. One whose page is gone from the host is
// taken off the list. A link the owner made is never changed. When an admin
// took the page down, or the owner switched an agent's off, no new one is made
// unasked: that is an error.
func (s *Service) agentLink(ctx context.Context, hostID string, req *sharingdomain.PublishRequest, snap library.Snapshot) (*sharingdomain.Sent, error) {
	sent, err := s.d.Store.ListActiveSent(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return nil, err
	}
	var owners *sharingdomain.Sent
	down, shut := false, false
	for i := range sent {
		c := &sent[i]
		// One that was not confirmed has no link yet: publishing takes it up again.
		if !c.PublicOn(hostID) || c.Unfinished() {
			continue
		}
		if c.Page.Shut(s.d.Clock.Now()) {
			shut = shut || c.ByAgent()
			continue
		}
		if !c.ByAgent() && (owners != nil || !c.Shows(req.Version, req.Sync)) {
			continue
		}
		state, err := s.usable(ctx, c, req, snap)
		if err != nil {
			return nil, err
		}
		switch {
		case state == LinkTakenDown:
			down = true
		case state == LinkGone:
		case c.ByAgent():
			return c, nil
		default:
			owners = c
		}
	}
	if owners == nil {
		return nil, mayMakeLink(down, shut)
	}
	return owners, nil
}

// mayMakeLink refuses a new link where an admin took the page down, or the
// owner switched an agent's off.
func mayMakeLink(down, shut bool) error {
	switch {
	case down:
		return errTakenDown()
	case shut:
		return errSwitchedOff()
	}
	return nil
}

// usable is the state of c's page; an agent's link is first made what req
// asks for.
func (s *Service) usable(ctx context.Context, c *sharingdomain.Sent, req *sharingdomain.PublishRequest, snap library.Snapshot) (LinkState, error) {
	if c.ByAgent() {
		return s.renewLink(ctx, c, req, snap)
	}
	return s.pageState(ctx, c), nil
}

// renewLink makes an agent's link what req asks for. LinkGone says that its
// page is not on the host any more, which only the host itself can say, and
// LinkTakenDown that an admin took it down.
func (s *Service) renewLink(ctx context.Context, c *sharingdomain.Sent, req *sharingdomain.PublishRequest, snap library.Snapshot) (LinkState, error) {
	by := librarydomain.ByAgent(req.SessionID, req.Owner)
	state, update := LinkUnknown, c.Version < snap.Version
	if !update {
		state = s.askPage(ctx, c)
		// Its page can't say whether it is still down: the host's answer to the same version does.
		update = c.Version == snap.Version && (state == LinkGone || state == LinkUnknown && s.knownState(c) == LinkTakenDown)
		if state != LinkGone {
			state = s.knownState(c)
		}
	}
	if update {
		err := s.updateTo(ctx, c, snap, by)
		if kernel.Is(err, kernel.KindNotFound) {
			return LinkGone, s.dropGone(ctx, c, by)
		}
		if err != nil {
			return LinkUnknown, err
		}
		state = s.knownState(c)
	}
	if state == LinkGone {
		return state, s.dropGone(ctx, c, by)
	}
	if state == LinkTakenDown || !req.Sync || c.SyncSet || c.Sync == sharingdomain.SyncAuto {
		return state, nil
	}
	return state, s.keepUpToDate(ctx, c, by)
}

// dropGone takes a link off the list whose page the host doesn't find. If
// the page may still be there, the link stays listed: the owner decides.
func (s *Service) dropGone(ctx context.Context, c *sharingdomain.Sent, by library.TraceActor) error {
	err := s.remove(ctx, c, by)
	if err == nil {
		return nil
	}
	problem := kernel.Conflict("the source doesn't find the page of this link, but the link may still work").
		WithFix("ask your human to remove the link in Share, then share it again")
	problem.Err = err
	return problem
}

// keepUpToDate turns Keep up to date on for an agent's link. The owner is
// told again: from now on the link shows work they have not seen.
func (s *Service) keepUpToDate(ctx context.Context, c *sharingdomain.Sent, by library.TraceActor) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		now := s.d.Clock.Now()
		if err := holdOriginal(ctx, r, c.Owner, c.ArtifactID); err != nil {
			return err
		}
		ok, err := r.SyncAgentLink(ctx, c.Owner, c.ID, now)
		if err != nil || !ok {
			return err
		}
		c.SetSync(true)
		if err := traceSent(ctx, r, c, sentAct{syncOf(c), by}, now); err != nil {
			return err
		}
		if err := rec.add(ctx, c.Owner, eventlogdomain.EventCopyPublished, c.ArtifactID, c.ID, now); err != nil {
			return err
		}
		return rec.add(ctx, c.Owner, sharingdomain.EventCopyChanged, c.ArtifactID, c.ID, now)
	})
}

// reserveLink counts one more link of a computer's agents against the hour's
// limit, with those being made right now, until release.
func (s *Service) reserveLink(ctx context.Context, owner kernel.OwnerID, machineID string) (release func(), err error) {
	key := string(owner) + " " + machineID
	s.claimsMu.Lock()
	s.linking[key]++
	making := s.linking[key]
	s.claimsMu.Unlock()
	release = func() {
		s.claimsMu.Lock()
		defer s.claimsMu.Unlock()
		if s.linking[key]--; s.linking[key] <= 0 {
			delete(s.linking, key)
		}
	}
	made, err := s.d.Store.CountAgentLinksSince(ctx, owner, machineID, s.d.Clock.Now().Add(-time.Hour))
	if err == nil && made+making > sharingdomain.AgentLinksPerHour {
		err = kernel.Forbidden("agents on this computer made %d public links in the last hour, the most allowed", sharingdomain.AgentLinksPerHour).
			WithFix("share it again later, or ask your human to share it in the app")
	}
	if err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// closeRequests closes the open requests for a place that has its link now.
func (s *Service) closeRequests(ctx context.Context, done *sharingdomain.PublishRequest) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := holdIfThere(ctx, r, done); err != nil {
			return err
		}
		waiting, err := samePlace(ctx, r, done)
		if err != nil {
			return err
		}
		for i := range waiting {
			if err := closeUnanswered(ctx, r, rec, &waiting[i], done.CreatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}
