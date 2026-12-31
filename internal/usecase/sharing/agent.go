package sharing

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// AgentShare is `cadenza share`. An agent publishes at once whatever it can
// open, to a host that lets agents publish. To any other host, and for every
// send to a person, it waits for the owner's OK as a publish request for the
// version the agent shares. Sharing the same version to the same place in the
// same way again answers with what is already there: the link, the waiting
// request, or the owner's no.
func (s *Service) AgentShare(ctx context.Context, a library.Actor, id string, in AgentShareInput) (AgentShareOutput, error) {
	ctx, endAction := s.startAction(ctx, a.Owner, agentAsk)
	defer endAction()
	if in.To != "" && in.ToPerson != "" {
		return AgentShareOutput{}, kernel.Invalid("choose only one place to share it").
			WithFix("leave out --to to send it to the person, or leave out --to-person to publish it")
	}
	if in.To == "" && in.ToPerson == "" {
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
	if in.To == "" {
		if req.HostID, err = s.personHost(ctx, a.Owner, in.Host); err != nil {
			return AgentShareOutput{}, err
		}
		return s.request(ctx, req)
	}
	h, err := s.publishHost(ctx, a.Owner, in.To)
	if err != nil {
		return AgentShareOutput{}, err
	}
	req.Dest, req.HostID, req.To = sharingdomain.DestHost, h.ID, ""
	if h.AgentsMayPublish {
		return s.publishUnasked(ctx, h, snap, req)
	}
	return s.request(ctx, req)
}

// publishHost is the source an agent named to publish to, if it takes copies.
func (s *Service) publishHost(ctx context.Context, owner kernel.OwnerID, name string) (*sharingdomain.Host, error) {
	h, err := s.hostNamed(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return nil, err
	}
	if !h.Publishes {
		return nil, kernel.Forbidden("publishing to %s is turned off", h.Name).
			WithFix("ask the owner to turn it on in Settings → Sharing → %s", h.Name)
	}
	return h, nil
}

// personHost is the id of the source an agent's send goes through: the one
// it named, else the one sendsThrough finds.
func (s *Service) personHost(ctx context.Context, owner kernel.OwnerID, name string) (string, error) {
	if name == "" {
		id, err := s.sendsThrough(ctx, owner)
		return id, askTheHuman(err)
	}
	h, err := s.hostNamed(ctx, owner, name)
	if err != nil {
		return "", err
	}
	return h.ID, s.checkHosted(h.URL)
}

// askTheHuman is err for an agent when only its human can do the fix.
func askTheHuman(err error) error {
	told, ok := errors.AsType[*kernel.Error](err)
	if !ok || told.Fix != fixSource {
		return err
	}
	out := *told
	out.Fix = "ask your human to " + told.Fix
	return &out
}

// answered is the earlier request whose copy is there and holds what req asks
// for, with that copy. A copy the owner changed since, by turning Keep up to date on or off,
// is an error: the agent must not think it does what it no longer does.
func answered(ctx context.Context, r Repo, earlier []sharingdomain.PublishRequest, req *sharingdomain.PublishRequest, closed closedPages) (*sharingdomain.PublishRequest, *sharingdomain.Sent, error) {
	for i := range earlier {
		e := &earlier[i]
		if e.Status != sharingdomain.RequestAllowed || !e.SameMode(req) {
			continue
		}
		sent, _, err := requestCopy(ctx, r, e)
		if err != nil {
			return nil, nil, err
		}
		// One that was not confirmed is not there yet: the agent asks, and the yes finishes it.
		if sent == nil || sent.Removed() || sent.Unfinished() || closed[sent.ID] != LinkUnknown {
			continue
		}
		if synced := sent.Sync == sharingdomain.SyncAuto; synced != req.Sync {
			if sent.SyncPaused {
				return nil, nil, kernel.Conflict("the copy is there, but Keep up to date is stopped for it: other people could edit this since").
					WithFix("don't ask again; only your human can turn it on, in Share")
			}
			now := "off"
			if synced {
				now = "on"
			}
			return nil, nil, kernel.Conflict("the copy is there, but your human turned Keep up to date %s for it", now).
				WithFix("don't ask again; they can change it in Share")
		}
		if req.Sync || sent.Version >= req.Version {
			return e, sent, nil
		}
	}
	return nil, nil, nil
}

// PublishRequestState is where a publish or send request the agent asked
// for stands: waiting, denied, or what allowing it made. A no reads as
// waiting until the owner can no longer press Undo (sharingdomain.UndoWindow).
func (s *Service) PublishRequestState(ctx context.Context, a library.Actor, id string) (AgentShareOutput, error) {
	ctx, endAction := s.startAction(ctx, a.Owner, agentAsk)
	defer endAction()
	req, err := s.askedRequest(ctx, a, id)
	if err != nil {
		return AgentShareOutput{}, err
	}
	if s.settleInterrupted(ctx, req) {
		if req, err = s.askedRequest(ctx, a, id); err != nil {
			return AgentShareOutput{}, err
		}
	}
	switch {
	case req.Waiting(), req.Undoable(s.d.Clock.Now()):
		return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: id}, nil
	case req.Status == sharingdomain.RequestDenied:
		return AgentShareOutput{Status: sharingdomain.ShareDenied, RequestID: id}, nil
	case req.Status == sharingdomain.RequestUnsendable:
		return AgentShareOutput{}, kernel.NotFound("your human allowed it, but nobody is %s there, so nothing was sent", req.To).
			WithFix("check the @name with your human or use their email, then share again")
	case req.Status == sharingdomain.RequestExpired:
		return AgentShareOutput{}, kernel.NotFound("request %s was closed without an answer", id).WithFix("share it again to ask again")
	}
	sent, _, err := requestCopy(ctx, s.d.Store, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	if sent != nil && s.pageState(ctx, sent) == LinkTakenDown {
		return AgentShareOutput{}, errTakenDown()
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
// session that may read the artifact follows it: asking for the same share
// would tell it no less. To every other session it doesn't exist, also to the
// first once it may no longer read. Of a deleted artifact that one hears only
// that its request was closed.
func (s *Service) askedRequest(ctx context.Context, a library.Actor, id string) (*sharingdomain.PublishRequest, error) {
	missing := kernel.NotFound("request %s not found", id)
	req, err := s.d.Store.GetPublishRequest(ctx, a.Owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missing
	}
	if err != nil {
		return nil, err
	}
	err = s.d.Artifacts.CheckRead(ctx, a, req.ArtifactID)
	if !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindForbidden) {
		return req, err
	}
	if req.SessionID != a.SessionID {
		return nil, missing
	}
	_, err = s.d.Artifacts.LatestVersion(ctx, a.Owner, req.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("request %s was closed", id).WithFix("go on without it")
	}
	return nil, cmp.Or(err, error(missing))
}

// request makes the publish request, unless an earlier one for the same place
// settles it: its copy is there, a public link shows it already, the owner said
// no (which covers every version and kind of copy), or it waits for the same
// answer. A page nobody can open settles nothing. One for an older version is
// closed: the work moved on, and the owner is asked anew. It is all read and written under the artifact's lock, which an
// answer takes too.
func (s *Service) request(ctx context.Context, req *sharingdomain.PublishRequest) (AgentShareOutput, error) {
	var done, undoable, waits *sharingdomain.PublishRequest
	var there *sharingdomain.Sent
	closed, err := s.closedPages(ctx, req)
	if err != nil {
		return AgentShareOutput{}, err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := canAsk(ctx, r, req); err != nil {
			return err
		}
		earlier, err := samePlace(ctx, r, req)
		if err != nil {
			return err
		}
		if done, there, err = answered(ctx, r, earlier, req, closed); err != nil {
			return err
		}
		if there == nil {
			if there, err = linkThere(ctx, r, req, closed); err != nil {
				return err
			}
		}
		if there != nil {
			return closeShown(ctx, r, rec, earlier, there, req.CreatedAt)
		}
		if undoable, err = refusedBefore(earlier, req); err != nil || undoable != nil {
			return err
		}
		if err := holdsNone(ctx, r, req); err != nil {
			return err
		}
		waits, err = askOnce(ctx, r, rec, earlier, req)
		return err
	})
	if err != nil {
		return AgentShareOutput{}, err
	}
	if done != nil {
		return s.doneOutput(ctx, done, there)
	}
	if there != nil {
		return AgentShareOutput{Status: sharingdomain.SharePublished, Link: there.Link, Sync: there.Sync == sharingdomain.SyncAuto}, nil
	}
	if undoable != nil {
		return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: undoable.ID}, nil
	}
	return AgentShareOutput{Status: sharingdomain.ShareWaiting, RequestID: waits.ID}, nil
}

// doneOutput is what an agent hears of the copy an earlier request made. Of a
// public link closedPages looked already whether it was taken down.
func (s *Service) doneOutput(ctx context.Context, done *sharingdomain.PublishRequest, there *sharingdomain.Sent) (AgentShareOutput, error) {
	if done.Dest == sharingdomain.DestPerson && s.pageState(ctx, there) == LinkTakenDown {
		return AgentShareOutput{}, errTakenDown()
	}
	out, _, err := s.recordedOutput(ctx, done, there)
	return out, err
}

// askOnce is the request that waits for the owner now: an earlier one that
// covers req, else req itself.
func askOnce(ctx context.Context, r Repo, rec *recorder, earlier []sharingdomain.PublishRequest, req *sharingdomain.PublishRequest) (*sharingdomain.PublishRequest, error) {
	waiting, err := stillCovered(ctx, r, rec, earlier, req)
	if err != nil {
		return nil, err
	}
	if waiting != nil {
		return waiting, mergeReason(ctx, r, rec, waiting, req)
	}
	return req, askAnew(ctx, r, rec, req)
}

// linkThere is a live public link on the source that already shows what req
// asks for, whoever made it: nothing would be new for the owner to decide.
func linkThere(ctx context.Context, r CopyRepo, req *sharingdomain.PublishRequest, closed closedPages) (*sharingdomain.Sent, error) {
	if req.Dest != sharingdomain.DestHost {
		return nil, nil
	}
	sent, err := r.ListActiveSent(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return nil, err
	}
	for i := range sent {
		if c := &sent[i]; c.PublicOn(req.HostID) && !c.Unfinished() && !c.TakenDown && closed[c.ID] == LinkUnknown && c.Shows(req.Version, req.Sync) {
			return c, nil
		}
	}
	return nil, nil
}

// closeShown closes the open requests that link already answers, without a yes.
// One to keep up to date stays open beside a link that does not.
func closeShown(ctx context.Context, r Repo, rec *recorder, earlier []sharingdomain.PublishRequest, link *sharingdomain.Sent, at time.Time) error {
	for i := range earlier {
		if e := &earlier[i]; e.Status == sharingdomain.RequestOpen && link.Shows(e.Version, e.Sync) {
			if err := closeUnanswered(ctx, r, rec, e, at); err != nil {
				return err
			}
		}
	}
	return nil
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
	return nil, errSaidNo()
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

// canAsk refuses a request whose source was replaced or removed, whose session
// ended or whose artifact was deleted since the agent called, and keeps all
// three as they are until the transaction ends.
func canAsk(ctx context.Context, r Repo, req *sharingdomain.PublishRequest) error {
	if there, err := holdHost(ctx, r, req.Owner, req.HostID); err != nil {
		return err
	} else if !there {
		return kernel.Conflict("the connection to that source was replaced or removed meanwhile").WithFix("share it again")
	}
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
	reqs, err := s.waitingRequests(ctx, owner)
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
		snap, err := s.shown(ctx, &reqs[i])
		if err != nil {
			return PublishRequestList{}, err
		}
		v.Title, v.Version, v.Number, v.Pages = snap.Title, snap.Version, snap.Number, snap.PageCount()
		out.Requests = append(out.Requests, v)
	}
	return out, nil
}

// shown is the version of its artifact a waiting request tells the owner
// about: the one an allow would send, which is the latest. It is empty once
// the artifact is gone. A request whose copy is already going out keeps the
// version that was allowed.
func (s *Service) shown(ctx context.Context, req *sharingdomain.PublishRequest) (library.Snapshot, error) {
	version := 0
	if req.Status == sharingdomain.RequestPublishing {
		version = req.Version
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, req.Owner, req.ArtifactID, version)
	if kernel.Is(err, kernel.KindNotFound) {
		return library.Snapshot{}, nil
	}
	return snap, err
}
