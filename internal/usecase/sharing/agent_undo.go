package sharing

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// UndoPublishDecision takes back the owner's no to an agent's publish or
// send request, which then waits for an answer again. A yes has no undo: the
// copy is out, and removing it is its own action.
func (s *Service) UndoPublishDecision(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		req, err := r.GetPublishRequest(ctx, owner, id)
		if kernel.Is(err, kernel.KindNotFound) {
			return kernel.NotFound("request %s not found", id)
		}
		if err != nil {
			return err
		}
		if err := req.CheckReopen(); err != nil {
			return err
		}
		there, err := holdHost(ctx, r, owner, req.HostID)
		if err != nil {
			return err
		}
		if !there {
			return kernel.Conflict("this request can't be reopened: the connection it was for was replaced or removed").WithFix("share it yourself in Share")
		}
		live, err := r.SubjectLive(ctx, owner, permissiondomain.ScopeMachine, req.MachineID)
		if err != nil {
			return err
		}
		if !live {
			return kernel.Conflict("this request can't be reopened: its CLI was removed").WithFix("share it yourself in Share")
		}
		if err := r.HoldArtifact(ctx, owner, req.ArtifactID); kernel.Is(err, kernel.KindNotFound) {
			return kernel.Conflict("this request can't be reopened: its artifact was deleted")
		} else if err != nil {
			return err
		}
		ok, err := r.ReopenPublishRequest(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return notReopened(ctx, r, req)
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishChanged, req.ArtifactID, req.ID, s.d.Clock.Now())
	})
}

// notReopened says why a denied request didn't open again: the session that
// asked has ended, unless another call took back the answer first.
func notReopened(ctx context.Context, r Repo, req *sharingdomain.PublishRequest) error {
	now, err := r.GetPublishRequest(ctx, req.Owner, req.ID)
	if err != nil {
		return err
	}
	if now.CheckReopen() == nil {
		return kernel.Conflict("this request can't be reopened: the agent session that asked has ended").WithFix("share it yourself in Share")
	}
	return kernel.Conflict("this request has no answer to undo")
}

// releasePublish puts a claimed allow whose copy failed back to open. It
// closes instead when nothing can be allowed from it any more: its CLI, its
// session, its artifact or the source it was for is gone, the agent asked about a newer version meanwhile, or
// hopeless says so.
func (s *Service) releasePublish(ctx context.Context, req *sharingdomain.PublishRequest, hopeless bool) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		there, err := holdHost(ctx, r, req.Owner, req.HostID)
		if err != nil {
			return err
		}
		if _, err := r.SubjectLive(ctx, req.Owner, permissiondomain.ScopeMachine, req.MachineID); err != nil {
			return err
		}
		if err := holdIfThere(ctx, r, req); err != nil {
			return err
		}
		if err := r.ReleasePublishRequest(ctx, req.Owner, req.ID); err != nil {
			return err
		}
		others, err := samePlace(ctx, r, req)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		left, err := r.GetPublishRequest(ctx, req.Owner, req.ID)
		if err != nil {
			return err
		}
		kind := sharingdomain.EventPublishChanged
		switch {
		case !left.Waiting():
			kind = sharingdomain.EventPublishDecided // wakes the agents that wait for it
		case hopeless || !there || slices.ContainsFunc(others, func(o sharingdomain.PublishRequest) bool { return o.Waiting() && o.SameMode(req) }):
			return closeUnanswered(ctx, r, rec, req, now)
		}
		return rec.add(ctx, req.Owner, kind, req.ArtifactID, req.ID, now)
	})
}
