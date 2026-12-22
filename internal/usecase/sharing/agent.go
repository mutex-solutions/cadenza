package sharing

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// AgentShare is `cadenza share`. Reading never grants
// publishing: an agent publishes its own work at once to a host that lets
// agents publish; anything else, and every send to a person, waits for the
// owner's OK as a publish request.
func (s *Service) AgentShare(ctx context.Context, a library.Actor, id string, in AgentShareInput) (AgentShareOutput, error) {
	if (in.To == "") == (in.ToPerson == "") {
		return AgentShareOutput{}, kernel.Invalid("say where to share it").
			WithFix("use --to <host> to publish, or --to-person <email|@handle> to send")
	}
	snap, err := s.d.Artifacts.AgentSnapshot(ctx, a, id)
	if err != nil {
		return AgentShareOutput{}, err
	}
	req := &sharingdomain.PublishRequest{ID: kernel.NewID("pr"), Owner: a.Owner, SessionID: a.SessionID, MachineID: a.MachineID, Agent: a.Agent,
		ArtifactID: id, Dest: sharingdomain.DestPerson, To: strings.TrimSpace(in.ToPerson), Sync: in.Sync, Status: sharingdomain.RequestOpen, CreatedAt: s.d.Clock.Now()}
	if in.To != "" {
		h, err := s.hostNamed(ctx, a.Owner, in.To)
		if err != nil {
			return AgentShareOutput{}, err
		}
		if err := s.checkHosted(h.URL); err != nil {
			return AgentShareOutput{}, err
		}
		if !h.Publishes {
			return AgentShareOutput{}, kernel.Forbidden("publishing to %s is turned off", h.Name).
				WithFix("ask the owner to turn it on in Settings → Sharing → %s", h.Name)
		}
		if snap.Own && h.AgentsMayPublish {
			out, err := s.publish(ctx, h, outgoing{owner: a.Owner, artifactID: id, snap: snap, sync: in.Sync, sentBy: accessdomain.AgentLabel(a.Agent), ownWork: true})
			return AgentShareOutput{Status: sharingdomain.SharePublished, Link: out.Link}, err
		}
		req.Dest, req.HostID, req.To = sharingdomain.DestHost, h.ID, ""
	} else if in.Host != "" {
		h, err := s.hostNamed(ctx, a.Owner, in.Host)
		if err != nil {
			return AgentShareOutput{}, err
		}
		if err := s.checkHosted(h.URL); err != nil {
			return AgentShareOutput{}, err
		}
		req.HostID = h.ID
	}
	return s.request(ctx, req)
}

func (s *Service) request(ctx context.Context, req *sharingdomain.PublishRequest) (AgentShareOutput, error) {
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		open, err := r.ListOpenPublishRequests(ctx, req.Owner)
		if err != nil {
			return err
		}
		if err := sharingdomain.CheckOpen(open, req.SessionID); err != nil {
			return err
		}
		if err := r.CreatePublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, req.Owner, eventlogdomain.EventPublishRequested, req.ArtifactID, req.ID, req.CreatedAt)
	})
	if err != nil {
		return AgentShareOutput{}, err
	}
	return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: req.ID}, nil
}

// PublishRequests lists agents' publish and send requests waiting for the owner.
func (s *Service) PublishRequests(ctx context.Context, owner kernel.OwnerID) (PublishRequestList, error) {
	reqs, err := s.d.Store.ListOpenPublishRequests(ctx, owner)
	if err != nil {
		return PublishRequestList{}, err
	}
	out := PublishRequestList{Requests: make([]PublishRequestView, 0, len(reqs))}
	for i := range reqs {
		host := ""
		if reqs[i].HostID != "" {
			h, err := s.host(ctx, s.d.Store, owner, reqs[i].HostID)
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return PublishRequestList{}, err
			}
			if h != nil {
				host = h.Name
			}
		}
		out.Requests = append(out.Requests, requestView(&reqs[i], host))
	}
	return out, nil
}

// DecidePublish answers an agent's publish or send request. Allowed, it
// goes out under the owner's name, "sent by" the agent. An allow
// claims the request before the copy goes out, so only one answer can run;
// a failed copy returns it to open, and a retry after a crash finds the
// copy already recorded by its stable id instead of sending a second one.
func (s *Service) DecidePublish(ctx context.Context, owner kernel.OwnerID, id, decision string) (AgentShareOutput, error) {
	req, err := s.d.Store.GetPublishRequest(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return AgentShareOutput{}, kernel.NotFound("request %s not found", id)
	}
	if err != nil {
		return AgentShareOutput{}, err
	}
	if err := sharingdomain.CheckDecision(decision); err != nil {
		return AgentShareOutput{}, err
	}
	now := s.d.Clock.Now()
	if decision == sharingdomain.PublishDeny {
		if err := req.Decide(decision, now); err != nil {
			return AgentShareOutput{}, err
		}
		return AgentShareOutput{Status: req.Status}, s.recordDecision(ctx, owner, req)
	}
	return s.allowPublish(ctx, owner, req, now)
}

// allowPublish claims and carries out an allowed request, resuming a claim
// left by a crash without repeating a copy that already went out.
func (s *Service) allowPublish(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest, now time.Time) (AgentShareOutput, error) {
	switch req.Status {
	case sharingdomain.RequestOpen, sharingdomain.RequestPublishing:
	default:
		return AgentShareOutput{}, kernel.Conflict("this request was already answered")
	}
	if !s.claimPublish(req.ID) {
		return AgentShareOutput{}, kernel.Conflict("this request is already being answered")
	}
	defer s.releasePublishClaim(req.ID)
	if req.Status == sharingdomain.RequestOpen {
		if err := req.ClaimAllow(now); err != nil {
			return AgentShareOutput{}, err
		}
		ok, err := s.d.Store.ClaimPublishRequest(ctx, owner, req.ID, now)
		if err != nil {
			return AgentShareOutput{}, err
		}
		if !ok {
			return AgentShareOutput{}, kernel.Conflict("this request was already answered")
		}
	} else if req.DecidedAt.IsZero() {
		req.DecidedAt = now
	}
	if out, found, err := s.recordedOutput(ctx, req); err != nil {
		return AgentShareOutput{}, err
	} else if found {
		if err := s.finishAllowed(ctx, owner, req); err != nil {
			return AgentShareOutput{}, err
		}
		return out, nil
	}
	out, err := s.carryOut(ctx, req)
	if err != nil {
		return AgentShareOutput{}, errors.Join(err, s.d.Store.ReleasePublishRequest(ctx, owner, req.ID))
	}
	if err := s.finishAllowed(ctx, owner, req); err != nil {
		return AgentShareOutput{}, err
	}
	return out, nil
}

func (s *Service) claimPublish(id string) bool {
	s.claimsMu.Lock()
	defer s.claimsMu.Unlock()
	if s.claims[id] {
		return false
	}
	s.claims[id] = true
	return true
}

func (s *Service) releasePublishClaim(id string) {
	s.claimsMu.Lock()
	delete(s.claims, id)
	s.claimsMu.Unlock()
}

// publishSentID is the copy's stable id for one request, so a retried
// side effect finds the copy its first attempt recorded.
func publishSentID(reqID string) string { return kernel.DerivedID("sc", reqID) }

// recordedOutput returns the output of the copy an earlier attempt of req
// already recorded, if any.
func (s *Service) recordedOutput(ctx context.Context, req *sharingdomain.PublishRequest) (AgentShareOutput, bool, error) {
	sent, err := s.d.Store.GetSent(ctx, req.Owner, publishSentID(req.ID))
	if kernel.Is(err, kernel.KindNotFound) {
		return AgentShareOutput{}, false, nil
	}
	if err != nil {
		return AgentShareOutput{}, false, err
	}
	if req.Dest == sharingdomain.DestHost {
		return AgentShareOutput{Status: sharingdomain.SharePublished, Link: sent.Link}, true, nil
	}
	w, err := s.sentWire(ctx, sent, "")
	if err != nil {
		return AgentShareOutput{}, false, err
	}
	return AgentShareOutput{Status: w.State}, true, nil
}

func (s *Service) recordDecision(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.UpdatePublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishDecided, req.ArtifactID, req.ID, req.DecidedAt)
	})
}

func (s *Service) finishAllowed(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest) error {
	req.Status = sharingdomain.RequestAllowed
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.FinishPublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishDecided, req.ArtifactID, req.ID, req.DecidedAt)
	})
}

func (s *Service) carryOut(ctx context.Context, req *sharingdomain.PublishRequest) (AgentShareOutput, error) {
	snap, err := s.d.Artifacts.Snapshot(ctx, req.Owner, req.ArtifactID, 0)
	if err != nil {
		return AgentShareOutput{}, err
	}
	by := accessdomain.AgentLabel(req.Agent)
	sentID := publishSentID(req.ID)
	if req.Dest == sharingdomain.DestHost {
		h, err := s.host(ctx, s.d.Store, req.Owner, req.HostID)
		if err != nil {
			return AgentShareOutput{}, err
		}
		out, err := s.publish(ctx, h, outgoing{owner: req.Owner, artifactID: req.ArtifactID, snap: snap, sync: req.Sync,
			sentBy: by, sentID: sentID})
		return AgentShareOutput{Status: sharingdomain.SharePublished, Link: out.Link}, err
	}
	out, err := s.send(ctx, sending{owner: req.Owner, artifactID: req.ArtifactID, snap: snap,
		in: SendInput{To: req.To, HostID: req.HostID, Sync: req.Sync}, sentBy: by, sentID: sentID})
	return AgentShareOutput{Status: out.State}, err
}
