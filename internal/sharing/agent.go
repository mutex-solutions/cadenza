package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// maxOpenPerSession is how many publish requests one agent session may
// have waiting, as for access requests (R70).
const maxOpenPerSession = 5

// AgentShare is `cadenza share` (R29, R41). Reading never grants
// publishing: an agent publishes its own work at once to a host that lets
// agents publish; anything else, and every send to a person, waits for the
// owner's OK as a publish request.
func (s *Service) AgentShare(ctx context.Context, a library.Actor, id string, in spec.AgentShareInput) (spec.AgentShareOutput, error) {
	if (in.To == "") == (in.ToPerson == "") {
		return spec.AgentShareOutput{}, kernel.Invalid("say where to share it").
			WithFix("use --to <host> to publish, or --to-person <email|@handle> to send")
	}
	snap, err := s.artifacts.AgentSnapshot(ctx, a, id)
	if err != nil {
		return spec.AgentShareOutput{}, err
	}
	req := &PublishRequest{ID: kernel.NewID("pr"), Owner: a.Owner, SessionID: a.SessionID, MachineID: a.MachineID, Agent: a.Agent,
		ArtifactID: id, Dest: spec.DestPerson, To: strings.TrimSpace(in.ToPerson), Sync: in.Sync, Status: RequestOpen, CreatedAt: s.clock.Now()}
	if in.To != "" {
		h, err := s.hostNamed(ctx, a.Owner, in.To)
		if err != nil {
			return spec.AgentShareOutput{}, err
		}
		if snap.Own && h.AgentsMayPublish && h.Publishes {
			out, err := s.publish(ctx, a.Owner, h, id, snap, in.Sync, access.AgentLabel(a.Agent))
			return spec.AgentShareOutput{Status: spec.SharePublished, Link: out.Link}, err
		}
		req.Dest, req.HostID, req.To = spec.DestHost, h.ID, ""
	} else if in.Host != "" {
		h, err := s.hostNamed(ctx, a.Owner, in.Host)
		if err != nil {
			return spec.AgentShareOutput{}, err
		}
		req.HostID = h.ID
	}
	return s.request(ctx, req)
}

func (s *Service) request(ctx context.Context, req *PublishRequest) (spec.AgentShareOutput, error) {
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		open, err := r.ListOpenPublishRequests(ctx, req.Owner)
		if err != nil {
			return err
		}
		n := 0
		for _, o := range open {
			if o.SessionID == req.SessionID {
				n++
			}
		}
		if n >= maxOpenPerSession {
			return kernel.Forbidden("you have %d publish requests waiting, the most for one session", maxOpenPerSession).
				WithFix("wait for your human to answer them")
		}
		if err := r.CreatePublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, req.Owner, spec.EventPublishRequested, req.ArtifactID, req.ID, req.CreatedAt)
	})
	if err != nil {
		return spec.AgentShareOutput{}, err
	}
	return spec.AgentShareOutput{Status: spec.ShareWaiting, RequestID: req.ID}, nil
}

// PublishRequests lists agents' publish and send requests waiting for the owner.
func (s *Service) PublishRequests(ctx context.Context, owner kernel.OwnerID) (spec.PublishRequestList, error) {
	reqs, err := s.store.ListOpenPublishRequests(ctx, owner)
	if err != nil {
		return spec.PublishRequestList{}, err
	}
	out := spec.PublishRequestList{Requests: make([]spec.PublishRequest, 0, len(reqs))}
	for i := range reqs {
		host := ""
		if reqs[i].HostID != "" {
			h, err := s.host(ctx, s.store, owner, reqs[i].HostID)
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return spec.PublishRequestList{}, err
			}
			if h != nil {
				host = h.Name
			}
		}
		out.Requests = append(out.Requests, reqs[i].Wire(host))
	}
	return out, nil
}

// DecidePublish answers an agent's publish or send request. Allowed, it
// goes out under the owner's name, "sent by" the agent (R41).
func (s *Service) DecidePublish(ctx context.Context, owner kernel.OwnerID, id, decision string) (spec.AgentShareOutput, error) {
	req, err := s.store.GetPublishRequest(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return spec.AgentShareOutput{}, kernel.NotFound("request %s not found", id)
	}
	if err != nil {
		return spec.AgentShareOutput{}, err
	}
	if err := req.Decide(decision, s.clock.Now()); err != nil {
		return spec.AgentShareOutput{}, err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.UpdatePublishRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, owner, spec.EventPublishDecided, req.ArtifactID, req.ID, req.DecidedAt)
	})
	if err != nil || req.Status == RequestDenied {
		return spec.AgentShareOutput{Status: req.Status}, err
	}
	return s.carryOut(ctx, req)
}

// carryOut publishes or sends what the owner allowed.
func (s *Service) carryOut(ctx context.Context, req *PublishRequest) (spec.AgentShareOutput, error) {
	snap, err := s.artifacts.Snapshot(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return spec.AgentShareOutput{}, err
	}
	by := access.AgentLabel(req.Agent)
	if req.Dest == spec.DestHost {
		h, err := s.host(ctx, s.store, req.Owner, req.HostID)
		if err != nil {
			return spec.AgentShareOutput{}, err
		}
		out, err := s.publish(ctx, req.Owner, h, req.ArtifactID, snap, req.Sync, by)
		return spec.AgentShareOutput{Status: spec.SharePublished, Link: out.Link}, err
	}
	out, err := s.send(ctx, req.Owner, req.ArtifactID, snap, spec.SendInput{To: req.To, HostID: req.HostID, Sync: req.Sync}, by)
	return spec.AgentShareOutput{Status: out.State}, err
}
