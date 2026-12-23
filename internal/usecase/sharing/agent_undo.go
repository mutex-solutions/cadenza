package sharing

import (
	"context"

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
		ok, err := r.ReopenPublishRequest(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.Conflict("this request can't be reopened: its CLI was removed").WithFix("share it yourself in Share")
		}
		return rec.add(ctx, owner, sharingdomain.EventPublishChanged, req.ArtifactID, req.ID, s.d.Clock.Now())
	})
}
