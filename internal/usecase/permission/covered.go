package permission

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// answerCovered answers the waiting requests, for one artifact or with "" for
// all, that a change by the owner has settled: the agent may do now what it
// asked for. Its wait ends, and no card asks the owner for what it has. No
// grant is made, so taking the change back takes the access back too. It runs
// after the change is stored, one transaction for each request, and leaves a
// request that was answered meanwhile alone.
func (s *Service) answerCovered(ctx context.Context, owner kernel.OwnerID, artifactID string) error {
	rows, err := s.store.ListOpenRequests(ctx, owner, s.clock.Now())
	if err != nil {
		return err
	}
	for i := range rows {
		req := &rows[i].Request
		if artifactID != "" && req.ArtifactID != artifactID {
			continue
		}
		if err := s.close(ctx, req); err != nil && !kernel.Is(err, kernel.KindConflict) {
			return err
		}
	}
	return nil
}

// A member's read request is the only way another person's artifact can
// be the target. Owner settings and direct grants use the owner lookup.
func (req *Request) lockTarget(ctx context.Context, r Repo) (permissiondomain.Artifact, error) {
	a, err := r.LockRequestArtifact(ctx, req.Owner, req.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) || a.Shared && req.WantsEdit {
		return permissiondomain.Artifact{}, NotFound(req.ArtifactID)
	}
	return a, err
}

func (req *Request) covered(ctx context.Context, r Repo, a permissiondomain.Artifact) (bool, error) {
	v := permissiondomain.Viewer{Owner: req.Owner, MachineID: req.MachineID, SessionID: req.SessionID}
	p, err := policyFrom(ctx, r, v, a.ID)
	if err != nil {
		return false, err
	}
	if req.WantsEdit {
		return p.MayEdit(a), nil
	}
	return p.Decide(a) == permissiondomain.Read, nil
}

// Check coverage while holding the same locks as a new request. A concurrent
// departure either expires the request first or follows this decision.
func (s *Service) close(ctx context.Context, req *Request) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockRequests(ctx, req.Owner, req.MachineID); err != nil {
			return err
		}
		a, err := req.lockTarget(ctx, r)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		covered, err := req.covered(ctx, r, a)
		if err != nil || !covered {
			return err
		}
		now := s.clock.Now()
		req.Status, req.DecidedAt = permissiondomain.RequestAllowed, &now
		if err := r.UpdateRequest(ctx, req); err != nil {
			return err
		}
		e := s.event(req.Owner, eventlogdomain.EventAccessDecided, req.ArtifactID, req.ID, now)
		e.SessionID = req.SessionID
		return rec.add(ctx, e)
	})
}
