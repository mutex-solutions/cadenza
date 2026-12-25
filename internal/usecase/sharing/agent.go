package sharing

import (
	"context"
	"errors"
	"slices"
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
// owner's OK as a publish request for the version the agent shares. Sharing
// the same version to the same place in the same way again answers with what
// is already there: the link, the waiting request, or the owner's no.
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
		ArtifactID: id, Dest: sharingdomain.DestPerson, To: strings.TrimSpace(in.ToPerson), Sync: in.Sync, Version: snap.Version, Reason: reason, Status: sharingdomain.RequestOpen, CreatedAt: s.d.Clock.Now()}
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
	return s.request(ctx, req)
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
		// One that was not confirmed has no link yet: publishing takes it up again.
		if c.Audience != sharingdomain.AudiencePublic || c.HostID != hostID || c.Unfinished() {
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

// answered is the earlier request whose copy is there and holds what req asks
// for. A copy the owner changed since, by turning Keep up to date on or off,
// is an error: the agent must not think it does what it no longer does.
func answered(ctx context.Context, r Repo, earlier []sharingdomain.PublishRequest, req *sharingdomain.PublishRequest) (*sharingdomain.PublishRequest, error) {
	for i := range earlier {
		e := &earlier[i]
		if e.Status != sharingdomain.RequestAllowed || !e.SameMode(req) {
			continue
		}
		sent, _, err := requestCopy(ctx, r, e)
		if err != nil {
			return nil, err
		}
		// One that was not confirmed is not there yet: the agent asks, and the yes finishes it.
		if sent == nil || sent.Removed() || sent.Unfinished() {
			continue
		}
		if synced := sent.Sync == sharingdomain.SyncAuto; synced != req.Sync {
			now := "off"
			if synced {
				now = "on"
			}
			return nil, kernel.Conflict("the copy is there, but your human turned Keep up to date %s for it", now).
				WithFix("don't ask again; they can change it in Share")
		}
		if req.Sync || sent.Version >= req.Version {
			return e, nil
		}
	}
	return nil, nil
}

// PublishRequestState is where a publish or send request the agent asked
// for stands: waiting, denied, or what allowing it made. A no reads as
// waiting until the owner can no longer press Undo (sharingdomain.UndoWindow).
func (s *Service) PublishRequestState(ctx context.Context, a library.Actor, id string) (AgentShareOutput, error) {
	req, err := s.askedRequest(ctx, a, id)
	if err != nil {
		return AgentShareOutput{}, err
	}
	switch {
	case req.Waiting(), req.Undoable(s.d.Clock.Now()):
		return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: id}, nil
	case req.Status == sharingdomain.RequestDenied:
		return AgentShareOutput{Status: sharingdomain.ShareDenied, RequestID: id}, nil
	case req.Status == sharingdomain.RequestUnsendable:
		return AgentShareOutput{}, kernel.NotFound("your human allowed it, but nobody is %s there, so nothing was sent", req.To).
			WithFix("check the handle with your human or use their email, then share again")
	case req.Status == sharingdomain.RequestExpired:
		return AgentShareOutput{}, kernel.NotFound("request %s was closed without an answer", id).WithFix("share it again to ask again")
	}
	sent, _, err := requestCopy(ctx, s.d.Store, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	out, found, err := s.recordedOutput(ctx, req, sent)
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

// request makes the publish request, unless an earlier one for the same place
// settles it: its copy is there, the owner said no (which covers every version
// and kind of copy), or it waits for the same answer. One for an older version
// is closed: the work moved on, and the owner is asked anew. It is all read
// and written under the artifact's lock, which an answer takes too.
func (s *Service) request(ctx context.Context, req *sharingdomain.PublishRequest) (AgentShareOutput, error) {
	var done, undoable *sharingdomain.PublishRequest
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := canAsk(ctx, r, req); err != nil {
			return err
		}
		earlier, err := samePlace(ctx, r, req)
		if err != nil {
			return err
		}
		if done, err = answered(ctx, r, earlier, req); err != nil || done != nil {
			return err
		}
		if undoable, err = refusedBefore(earlier, req); err != nil || undoable != nil {
			return err
		}
		if err := holdsNone(ctx, r, req); err != nil {
			return err
		}
		waiting, err := stillCovered(ctx, r, rec, earlier, req)
		if err != nil {
			return err
		}
		if waiting != nil {
			repeat := req
			req = waiting
			return mergeReason(ctx, r, rec, waiting, repeat)
		}
		return askAnew(ctx, r, rec, req)
	})
	if err != nil {
		return AgentShareOutput{}, err
	}
	if done != nil {
		sent, _, err := requestCopy(ctx, s.d.Store, done)
		if err != nil {
			return AgentShareOutput{}, err
		}
		out, _, err := s.recordedOutput(ctx, done, sent)
		return out, err
	}
	if undoable != nil {
		return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: undoable.ID}, nil
	}
	return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: req.ID}, nil
}

// askAnew stores a new request and tells the owner, if the session may have one more open.
func askAnew(ctx context.Context, r Repo, rec *recorder, req *sharingdomain.PublishRequest) error {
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
}

// refusedBefore says no again when the owner's last answer was no. While the
// owner can still press Undo, it returns that request instead: the agent is
// told it waits.
func refusedBefore(earlier []sharingdomain.PublishRequest, req *sharingdomain.PublishRequest) (*sharingdomain.PublishRequest, error) {
	if !sharingdomain.RefusedLast(earlier) {
		return nil, nil
	}
	if i := slices.IndexFunc(earlier, func(e sharingdomain.PublishRequest) bool { return e.Undoable(req.CreatedAt) }); i >= 0 {
		return &earlier[i], nil
	}
	return nil, kernel.Forbidden("your human said no to sharing this there").
		WithFix("don't ask again; they can share it themselves in the app")
}

// stillCovered is the waiting request whose answer settles req too. The
// waiting ones req replaces are closed.
func stillCovered(ctx context.Context, r Repo, rec *recorder, earlier []sharingdomain.PublishRequest, req *sharingdomain.PublishRequest) (*sharingdomain.PublishRequest, error) {
	for i := range earlier {
		e := &earlier[i]
		if !e.Waiting() || !e.SameMode(req) {
			continue
		}
		if e.Covers(req) {
			return e, nil
		}
		if err := closeUnanswered(ctx, r, rec, e, req.CreatedAt); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// samePlace is every request for the same place as req, newest first, without req itself.
func samePlace(ctx context.Context, r Repo, req *sharingdomain.PublishRequest) ([]sharingdomain.PublishRequest, error) {
	all, err := r.ListArtifactPublishRequests(ctx, req.Owner, req.ArtifactID)
	return slices.DeleteFunc(all, func(x sharingdomain.PublishRequest) bool { return x.ID == req.ID || !x.SamePlace(req) }), err
}

// holdsNone refuses to ask about a person who has a copy: they hold one, so
// the owner could never allow a second.
func holdsNone(ctx context.Context, r Repo, req *sharingdomain.PublishRequest) error {
	if req.Dest != sharingdomain.DestPerson {
		return nil
	}
	err := notSentYet(ctx, r, sending{owner: req.Owner, artifactID: req.ArtifactID, in: SendInput{To: req.To, HostID: req.HostID}},
		func(x *sharingdomain.Sent) bool { return sharingdomain.Address(x.To) == sharingdomain.Address(req.To) })
	if errors.Is(err, errHasCopy) {
		return kernel.Conflict("%s already has a copy of this", req.To).
			WithFix("don't ask again; your human can update it, or keep it up to date, in Share")
	}
	return err
}

// closeUnanswered closes an open request nothing can be allowed from any
// more. Agents waiting for its answer wake and are told so.
func closeUnanswered(ctx context.Context, r Repo, rec *recorder, old *sharingdomain.PublishRequest, at time.Time) error {
	if ok, err := r.ExpirePublishRequest(ctx, old.Owner, old.ID, at); err != nil || !ok {
		return err
	}
	return rec.add(ctx, old.Owner, sharingdomain.EventPublishDecided, old.ArtifactID, old.ID, at)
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
		if v.Title, v.Version, v.Number, err = s.shown(ctx, &reqs[i]); err != nil {
			return PublishRequestList{}, err
		}
		out.Requests = append(out.Requests, v)
	}
	return out, nil
}

// shown is what a waiting request tells the owner about its artifact: the
// title, and the version an allow would send, which is the latest, with its
// number among the versions. All are empty once the artifact is gone. A request
// whose copy is already going out keeps the version that was allowed.
func (s *Service) shown(ctx context.Context, req *sharingdomain.PublishRequest) (title string, version, number int, err error) {
	if req.Status == sharingdomain.RequestPublishing {
		version = req.Version
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, req.Owner, req.ArtifactID, version)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", 0, 0, nil
	}
	return snap.Title, snap.Version, snap.Number, err
}
