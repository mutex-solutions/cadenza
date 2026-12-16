package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// AgentShare is `cadenza share` (R29, R41). Reading never grants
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
		if snap.Own && h.AgentsMayPublish && h.Publishes {
			out, err := s.publish(ctx, h, outgoing{owner: a.Owner, artifactID: id, snap: snap, sync: in.Sync, sentBy: accessdomain.AgentLabel(a.Agent), ownWork: true})
			return AgentShareOutput{Status: sharingdomain.SharePublished, Link: out.Link}, err
		}
		req.Dest, req.HostID, req.To = sharingdomain.DestHost, h.ID, ""
	} else if in.Host != "" {
		h, err := s.hostNamed(ctx, a.Owner, in.Host)
		if err != nil {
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
// goes out under the owner's name, "sent by" the agent (R41). The request
// is marked allowed only once the copy went out, so a failed publish or
// send leaves it open to try again.
func (s *Service) DecidePublish(ctx context.Context, owner kernel.OwnerID, id, decision string) (AgentShareOutput, error) {
	req, err := s.d.Store.GetPublishRequest(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return AgentShareOutput{}, kernel.NotFound("request %s not found", id)
	}
	if err != nil {
		return AgentShareOutput{}, err
	}
	if err := req.Decide(decision, s.d.Clock.Now()); err != nil {
		return AgentShareOutput{}, err
	}
	if req.Status == sharingdomain.RequestDenied {
		return AgentShareOutput{Status: req.Status}, s.recordDecision(ctx, owner, req)
	}
	out, err := s.carryOut(ctx, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	if err := s.recordDecision(ctx, owner, req); err != nil {
		return AgentShareOutput{}, err
	}
	return out, nil
}

// recordDecision stores the request's answer and appends its event.
func (s *Service) recordDecision(ctx context.Context, owner kernel.OwnerID, req *sharingdomain.PublishRequest) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.UpdatePublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishDecided, req.ArtifactID, req.ID, req.DecidedAt)
	})
}

// carryOut publishes or sends what the owner allowed.
func (s *Service) carryOut(ctx context.Context, req *sharingdomain.PublishRequest) (AgentShareOutput, error) {
	snap, err := s.d.Artifacts.Snapshot(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return AgentShareOutput{}, err
	}
	by := accessdomain.AgentLabel(req.Agent)
	if req.Dest == sharingdomain.DestHost {
		h, err := s.host(ctx, s.d.Store, req.Owner, req.HostID)
		if err != nil {
			return AgentShareOutput{}, err
		}
		out, err := s.publish(ctx, h, outgoing{owner: req.Owner, artifactID: req.ArtifactID, snap: snap, sync: req.Sync, sentBy: by})
		return AgentShareOutput{Status: sharingdomain.SharePublished, Link: out.Link}, err
	}
	out, err := s.send(ctx, req.Owner, req.ArtifactID, snap, SendInput{To: req.To, HostID: req.HostID, Sync: req.Sync}, by)
	return AgentShareOutput{Status: out.State}, err
}
