package sharing

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// AgentShare is `cadenza share`. Reading never grants
// publishing: an agent publishes its own work at once to a host that lets
// agents publish; anything else, and every send to a person, waits for the
// owner's OK as a publish request. Sharing the same artifact to the same
// place again answers with what is already there: the link, the waiting
// request, or the owner's no.
func (s *Service) AgentShare(ctx context.Context, a library.Actor, id string, in AgentShareInput) (AgentShareOutput, error) {
	if (in.To == "") == (in.ToPerson == "") {
		return AgentShareOutput{}, kernel.Invalid("say where to share it").
			WithFix("use --to <host> to publish, or --to-person <email|@handle> to send")
	}
	reason, err := sharingdomain.CleanReason(in.Reason)
	if err != nil {
		return AgentShareOutput{}, err
	}
	snap, err := s.d.Artifacts.AgentSnapshot(ctx, a, id)
	if err != nil {
		return AgentShareOutput{}, err
	}
	req := &sharingdomain.PublishRequest{ID: kernel.NewID("pr"), Owner: a.Owner, SessionID: a.SessionID, MachineID: a.MachineID, Agent: a.Agent,
		ArtifactID: id, Dest: sharingdomain.DestPerson, To: strings.TrimSpace(in.ToPerson), Sync: in.Sync, Reason: reason, Status: sharingdomain.RequestOpen, CreatedAt: s.d.Clock.Now()}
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
			if link, found, err := s.publicLink(ctx, a.Owner, id, h.ID, snap.Version); err != nil || found {
				return AgentShareOutput{Status: sharingdomain.SharePublished, Link: link}, err
			}
			out, err := s.publish(ctx, h, outgoing{owner: a.Owner, artifactID: id, snap: snap, sync: in.Sync, sentBy: accessdomain.AgentLabel(a.Agent), ownWork: true})
			return AgentShareOutput{Status: sharingdomain.SharePublished, Link: out.Link}, err
		}
		req.Dest, req.HostID, req.To = sharingdomain.DestHost, h.ID, ""
	} else if req.HostID, err = s.personHost(ctx, a.Owner, in.Host); err != nil {
		return AgentShareOutput{}, err
	}
	return s.request(ctx, req, snap.Version)
}

// personHost is the id of the source an agent's send goes through: the one
// it named, else the one sendsThrough finds.
func (s *Service) personHost(ctx context.Context, owner kernel.OwnerID, name string) (string, error) {
	if name == "" {
		return s.sendsThrough(ctx, owner)
	}
	h, err := s.hostNamed(ctx, owner, name)
	if err != nil {
		return "", err
	}
	return h.ID, s.checkHosted(h.URL)
}

// publicLink is the link of the artifact's public copy already on a host,
// brought up to version first, so a repeated share does not make a second one.
func (s *Service) publicLink(ctx context.Context, owner kernel.OwnerID, artifactID, hostID string, version int) (string, bool, error) {
	sent, err := s.d.Store.ListActiveSent(ctx, owner, artifactID)
	if err != nil {
		return "", false, err
	}
	for i := range sent {
		c := &sent[i]
		if c.Audience != sharingdomain.AudiencePublic || c.HostID != hostID {
			continue
		}
		if c.Version < version {
			if err := s.update(ctx, c); err != nil {
				return "", false, err
			}
		}
		return c.Link, true, nil
	}
	return "", false, nil
}

// settled answers a share from the newest earlier request for the same
// thing, if that still stands: it is waiting, the owner said no, or the copy
// it made is there and holds this version.
func (s *Service) settled(ctx context.Context, req *sharingdomain.PublishRequest, version int) (AgentShareOutput, bool, error) {
	earlier, err := s.d.Store.ListArtifactPublishRequests(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return AgentShareOutput{}, false, err
	}
	for i := range earlier {
		e := &earlier[i]
		if !e.SameAsk(req) {
			continue
		}
		switch {
		case e.Waiting():
			err := s.tx(ctx, func(r Repo, rec *recorder) error { return mergeReason(ctx, r, rec, e, req) })
			return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: e.ID}, true, err
		case e.Status == sharingdomain.RequestDenied:
			return AgentShareOutput{}, false, kernel.Forbidden("your human said no to sharing this there").
				WithFix("don't ask again; they can share it themselves in the app")
		}
		sent, err := s.d.Store.GetSent(ctx, req.Owner, publishSentID(e.ID))
		if kernel.Is(err, kernel.KindNotFound) || (err == nil && (sent.Removed() || (sent.Version < version && sent.Sync != sharingdomain.SyncAuto))) {
			return AgentShareOutput{}, false, nil
		}
		if err != nil {
			return AgentShareOutput{}, false, err
		}
		return s.recordedOutput(ctx, e)
	}
	return AgentShareOutput{}, false, nil
}

// PublishRequestState is where a publish or send request the agent asked
// for stands: waiting, denied, or what allowing it made.
func (s *Service) PublishRequestState(ctx context.Context, a library.Actor, id string) (AgentShareOutput, error) {
	req, err := s.askedRequest(ctx, a, id)
	if err != nil {
		return AgentShareOutput{}, err
	}
	switch {
	case req.Waiting():
		return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: id}, nil
	case req.Status == sharingdomain.RequestDenied:
		return AgentShareOutput{Status: sharingdomain.ShareDenied, RequestID: id}, nil
	case req.Status == sharingdomain.RequestExpired:
		return AgentShareOutput{}, kernel.NotFound("request %s was closed without an answer", id).WithFix("share it again to ask again")
	}
	out, found, err := s.recordedOutput(ctx, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	if !found {
		out.Status = sharingdomain.RequestAllowed
	}
	out.RequestID = id
	return out, nil
}

// askedRequest is a request the agent may follow. Sessions that ask for the
// same share get one request, which names only the first of them, so any
// session that may read the artifact follows it too: asking for the same
// share would tell it no less. To every other session it doesn't exist.
func (s *Service) askedRequest(ctx context.Context, a library.Actor, id string) (*sharingdomain.PublishRequest, error) {
	missing := kernel.NotFound("request %s not found", id)
	req, err := s.d.Store.GetPublishRequest(ctx, a.Owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missing
	}
	if err != nil || req.SessionID == a.SessionID {
		return req, err
	}
	_, err = s.d.Artifacts.AgentSnapshot(ctx, a, req.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindForbidden) {
		return nil, missing
	}
	return req, err
}

func (s *Service) request(ctx context.Context, req *sharingdomain.PublishRequest, version int) (AgentShareOutput, error) {
	if out, found, err := s.settled(ctx, req, version); err != nil || found {
		return out, err
	}
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := canAsk(ctx, r, req); err != nil {
			return err
		}
		open, err := r.ListOpenPublishRequests(ctx, req.Owner)
		if err != nil {
			return err
		}
		for i := range open {
			if open[i].SameAsk(req) {
				repeat := req
				req = &open[i]
				return mergeReason(ctx, r, rec, req, repeat)
			}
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

// canAsk refuses a request whose session ended or whose artifact was deleted
// since the agent called, and keeps both as they are until the transaction ends.
func canAsk(ctx context.Context, r Repo, req *sharingdomain.PublishRequest) error {
	live, err := r.SubjectLive(ctx, req.Owner, permissiondomain.ScopeSession, req.SessionID)
	if err != nil {
		return err
	}
	if !live {
		return permission.SessionEnded()
	}
	if err := r.HoldArtifact(ctx, req.Owner, req.ArtifactID); kernel.Is(err, kernel.KindNotFound) {
		return permission.NotFound(req.ArtifactID)
	} else if err != nil {
		return err
	}
	return nil
}

// mergeReason gives a waiting request the newer reason of a repeat that its
// own session made, so the owner's card shows it. It never notifies.
func mergeReason(ctx context.Context, r Repo, rec *recorder, open, repeat *sharingdomain.PublishRequest) error {
	if !open.NewReason(repeat) {
		return nil
	}
	if ok, err := r.SetPublishRequestReason(ctx, open.Owner, open.ID, repeat.Reason); err != nil || !ok {
		return err
	}
	return rec.add(ctx, open.Owner, sharingdomain.EventPublishChanged, open.ArtifactID, open.ID, repeat.CreatedAt)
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
		v := requestView(&reqs[i], host)
		if v.Title, err = s.artifactTitle(ctx, owner, reqs[i].ArtifactID); err != nil {
			return PublishRequestList{}, err
		}
		out.Requests = append(out.Requests, v)
	}
	return out, nil
}

// artifactTitle is the artifact's title, or "" once it is gone.
func (s *Service) artifactTitle(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	snap, err := s.d.Artifacts.Snapshot(ctx, owner, id, 0)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", nil
	}
	return snap.Title, err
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
		return AgentShareOutput{}, errors.Join(err, s.releasePublish(ctx, req))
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
