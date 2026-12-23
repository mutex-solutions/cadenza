package sharing

import (
	"context"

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
			return kernel.Conflict("this request has no answer to undo")
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishChanged, req.ArtifactID, req.ID, s.d.Clock.Now())
	})
}

// releasePublish puts a claimed allow whose copy failed back to open, or
// closes it when its CLI or its artifact is gone.
func (s *Service) releasePublish(ctx context.Context, req *sharingdomain.PublishRequest) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if _, err := r.SubjectLive(ctx, req.Owner, permissiondomain.ScopeMachine, req.MachineID); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, req.Owner, req.ArtifactID); err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		return r.ReleasePublishRequest(ctx, req.Owner, req.ID)
	})
}
