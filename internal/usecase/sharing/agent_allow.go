package sharing

import (
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// PublishAnswer is the owner's answer to an agent's request.
type PublishAnswer struct {
	Decision string
	// Version is the one the owner was shown.
	Version int
	// As is the handle a send goes out as, when the owner had none others
	// could see.
	As string
}

// DecidePublish answers an agent's publish or send request. Allowed, it
// goes out under the owner's name: exactly the version
// the owner was shown, which the app names. If that is not the latest any
// more, nothing goes out and the owner decides again about the newer one. An
// allow claims the request before the copy goes out, so only one answer can run;
// a failed copy returns it to open, and a retry after a crash finds the
// copy already recorded by its stable id instead of sending a second one.
// No answer about a public link is taken while an agent publishes it itself.
func (s *Service) DecidePublish(ctx context.Context, owner kernel.OwnerID, id string, in PublishAnswer) (AgentShareOutput, error) {
	start := s.action
	if in.Decision == sharingdomain.PublishDeny {
		start = s.closingAction
	}
	ctx, endAction := start(ctx, owner)
	defer endAction()
	req, err := s.d.Store.GetPublishRequest(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return AgentShareOutput{}, kernel.NotFound("request %s not found", id)
	}
	if err != nil {
		return AgentShareOutput{}, err
	}
	if err := sharingdomain.CheckDecision(in.Decision); err != nil {
		return AgentShareOutput{}, err
	}
	if req.Dest == sharingdomain.DestHost {
		done, ok := s.claimPlace(req)
		if !ok {
			return AgentShareOutput{}, kernel.Conflict("a link to this is being made there right now").
				WithFix("look at the request again in a moment")
		}
		defer done()
	}
	now := s.d.Clock.Now()
	if in.Decision == sharingdomain.PublishDeny {
		if err := req.Decide(in.Decision, now); err != nil {
			return AgentShareOutput{}, err
		}
		if err := s.recordDecision(ctx, owner, req); err != nil {
			return AgentShareOutput{}, err
		}
		return AgentShareOutput{Status: req.Status}, s.takeBackRefused(ctx, req)
	}
	return s.allowPublish(ctx, owner, req, in, now)
}

// allowPublish claims and carries out an allowed request, resuming a claim
// left by a crash without repeating a copy that already went out.
func (s *Service) allowPublish(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest, in PublishAnswer, now time.Time) (AgentShareOutput, error) {
	if !s.claim(req.ID) {
		return AgentShareOutput{}, kernel.Conflict("this request is already being answered")
	}
	defer s.unclaim(req.ID)
	req, err := s.refreshClaim(ctx, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	copied, sentID, err := requestCopy(ctx, s.d.Store, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	// A copy that was not confirmed goes out again under its id, and its source finishes it.
	sent := copied != nil && !copied.Removed() && !copied.Unfinished()
	var out AgentShareOutput
	if sent {
		if out, _, err = s.recordedOutput(ctx, req, copied); err != nil {
			return AgentShareOutput{}, err
		}
	}
	var snap library.Snapshot
	if !sent {
		if snap, err = s.shownVersion(ctx, req, in.Version); err != nil {
			if req.Status == sharingdomain.RequestPublishing {
				cleanup, cancel := outlast(ctx, settleTime)
				defer cancel()
				err = errors.Join(err, s.releasePublish(cleanup, req, false))
			}
			return AgentShareOutput{}, err
		}
	}
	if err := s.markAllowed(ctx, owner, req, now); err != nil {
		return AgentShareOutput{}, err
	}
	if !sent {
		out, err = s.carryOut(ctx, req, snap, sentID, in.As)
	}
	ctx, cancel := outlast(ctx, settleTime)
	defer cancel()
	if err != nil {
		return AgentShareOutput{}, errors.Join(err, s.afterFailedSend(ctx, owner, req, err))
	}
	if err := s.finishAllowed(ctx, owner, req); err != nil {
		return AgentShareOutput{}, err
	}
	return out, nil
}

// refreshClaim checks whether a read settled an interrupted allow between
// looking up the request and taking its claim. Open requests are checked by
// ClaimPublishRequest when the decision is stored.
func (s *Service) refreshClaim(ctx context.Context, req *sharingdomain.PublishRequest) (*sharingdomain.PublishRequest, error) {
	if req.Status == sharingdomain.RequestPublishing {
		current, err := s.d.Store.GetPublishRequest(ctx, req.Owner, req.ID)
		if err != nil {
			return nil, err
		}
		req = current
	}
	if !req.Waiting() {
		return nil, kernel.Conflict("this request was already answered")
	}
	return req, nil
}

// markAllowed stores that an open request is being carried out; one a
// crash left that way keeps its mark.
func (s *Service) markAllowed(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest, now time.Time) error {
	if req.Status != sharingdomain.RequestOpen {
		if req.DecidedAt.IsZero() {
			req.DecidedAt = now
		}
		return nil
	}
	if err := req.ClaimAllow(now); err != nil {
		return err
	}
	ok, err := s.d.Store.ClaimPublishRequest(ctx, owner, req.ID, now, req.Version)
	if err != nil {
		return err
	}
	if !ok {
		return kernel.Conflict("this request was already answered")
	}
	return nil
}

// shownVersion is the version an allow sends: the latest, when that is the
// one the owner was shown. Otherwise nothing goes out and the owner is told
// why: the work moved on while the request waited, or the app names no
// version and so couldn't show all that would go out.
func (s *Service) shownVersion(ctx context.Context, req *sharingdomain.PublishRequest, version int) (library.Snapshot, error) {
	snap, err := s.d.Artifacts.Snapshot(ctx, req.Owner, req.ArtifactID, 0)
	if err != nil {
		return library.Snapshot{}, err
	}
	if version == 0 && !req.ShowsAll(snap.Version) {
		return library.Snapshot{}, kernel.Conflict("this app is too old to show which version would go out, or that it keeps up to date").
			WithFix("answer it in the web app, or update this app")
	}
	if version != 0 && version != snap.Version {
		return library.Snapshot{}, kernel.Conflict("this changed while the request waited: it is now version %d", snap.Number).
			WithFix("look at version %d, then answer again", snap.Number)
	}
	req.Version = snap.Version
	return snap, nil
}

// claim keeps key for one caller in this process until unclaim; false if it is taken.
func (s *Service) claim(id string) bool {
	s.claimsMu.Lock()
	defer s.claimsMu.Unlock()
	if s.claims[id] {
		return false
	}
	s.claims[id] = true
	return true
}

func (s *Service) claimed(id string) bool {
	s.claimsMu.Lock()
	defer s.claimsMu.Unlock()
	return s.claims[id]
}

func (s *Service) unclaim(id string) {
	s.claimsMu.Lock()
	delete(s.claims, id)
	s.claimsMu.Unlock()
}

// recordedOutput returns what the agent is told of sent, the copy req made
// (requestCopy); false while there is none or it was not confirmed.
func (s *Service) recordedOutput(ctx context.Context, req *sharingdomain.PublishRequest, sent *sharingdomain.Sent) (AgentShareOutput, bool, error) {
	if sent == nil || sent.Unfinished() {
		return AgentShareOutput{}, false, nil
	}
	if req.Dest == sharingdomain.DestHost {
		return AgentShareOutput{Status: sharingdomain.SharePublished, Link: sent.Link, Sync: sent.Sync == sharingdomain.SyncAuto,
			Note: pausedNote(req.Sync, sent.SyncPaused)}, true, nil
	}
	w, err := s.sentWire(ctx, sent, "")
	if err != nil {
		return AgentShareOutput{}, false, err
	}
	return AgentShareOutput{Status: w.State, Note: pausedNote(req.Sync, w.SyncPaused)}, true, nil
}

// holdIfThere takes the lock of the request's artifact, which an agent asking
// again takes too, so each sees what the other did.
func holdIfThere(ctx context.Context, r Repo, req *sharingdomain.PublishRequest) error {
	return holdOriginal(ctx, r, req.Owner, req.ArtifactID)
}

func (s *Service) recordDecision(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		// A replacement carries refusals forward or closes the unanswered request.
		if req.HostID != "" {
			if err := r.LockOwner(ctx, owner); err != nil {
				return err
			}
		}
		if err := holdIfThere(ctx, r, req); err != nil {
			return err
		}
		if err := r.UpdatePublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishDecided, req.ArtifactID, req.ID, req.DecidedAt)
	})
}

// afterFailedSend puts a claimed request whose copy didn't go out back for
// another try. When nobody has the handle, here or on the source, no later try
// can send it: the request closes, and the agent that waits hears why. It also
// closes when the source it was for was replaced or removed. If the copy did go
// out and only what came after it failed, the yes is recorded.
func (s *Service) afterFailedSend(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest, cause error) error {
	if kernel.HasReason(cause, kernel.ReasonNobody) {
		req.Status = sharingdomain.RequestUnsendable
		return s.finishRequest(ctx, owner, req)
	}
	if confirmed, err := confirmedRequest(ctx, s.d.Store, req); err != nil {
		return err
	} else if confirmed {
		return s.finishAllowed(ctx, owner, req)
	}
	return s.releasePublish(ctx, req, errors.Is(cause, errHasCopy))
}

// finishAllowed records the yes. A person now holds their one copy, so other
// requests to send it to them close.
func (s *Service) finishAllowed(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest) error {
	req.Status = sharingdomain.RequestAllowed
	return s.finishRequest(ctx, owner, req)
}

// finishRequest stores the end of a claimed request and tells who waits.
func (s *Service) finishRequest(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := holdIfThere(ctx, r, req); err != nil {
			return err
		}
		if err := r.FinishPublishRequest(ctx, req); err != nil {
			return err
		}
		if req.Status == sharingdomain.RequestAllowed && req.Dest == sharingdomain.DestPerson {
			others, err := samePlace(ctx, r, req)
			if err != nil {
				return err
			}
			for i := range others {
				if err := closeUnanswered(ctx, r, rec, &others[i], req.DecidedAt); err != nil {
					return err
				}
			}
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishDecided, req.ArtifactID, req.ID, req.DecidedAt)
	})
}

// carryOut sends snap, the version the owner allowed.
func (s *Service) carryOut(ctx context.Context, req *sharingdomain.PublishRequest, snap library.Snapshot, sentID, as string) (AgentShareOutput, error) {
	by := accessdomain.AgentLabel(req.Agent)
	if req.Dest == sharingdomain.DestHost {
		h, err := s.host(ctx, s.d.Store, req.Owner, req.HostID)
		if err != nil {
			return AgentShareOutput{}, err
		}
		out, err := s.publish(ctx, h, outgoing{owner: req.Owner, artifactID: req.ArtifactID, snap: snap, sync: req.Sync,
			sentBy: by, machineID: req.MachineID, sentID: sentID})
		return AgentShareOutput{Status: sharingdomain.SharePublished, Link: out.Link, Sync: out.Sync == sharingdomain.SyncAuto}, err
	}
	out, err := s.send(ctx, sending{owner: req.Owner, artifactID: req.ArtifactID, snap: snap,
		in: SendInput{To: req.To, HostID: req.HostID, Sync: req.Sync, As: as}, sentBy: by, machineID: req.MachineID, sentID: sentID})
	return AgentShareOutput{Status: out.State}, err
}
