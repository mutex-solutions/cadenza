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
		ok, err := s.covered(ctx, req)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := s.close(ctx, req); err != nil && !kernel.Is(err, kernel.KindConflict) {
			return err
		}
	}
	return nil
}

// covered reports whether the session that made req may do what it asks for.
func (s *Service) covered(ctx context.Context, req *Request) (bool, error) {
	a, err := s.artifacts.Artifact(ctx, req.Owner, req.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	p, err := s.Policy(ctx, permissiondomain.Viewer{Owner: req.Owner, MachineID: req.MachineID, SessionID: req.SessionID}, a.ID)
	if err != nil {
		return false, err
	}
	if req.WantsEdit {
		return p.MayEdit(a), nil
	}
	return p.Decide(a) == permissiondomain.Read, nil
}

// close stores that req was allowed, which wakes the agent that waits on it.
func (s *Service) close(ctx context.Context, req *Request) error {
	now := s.clock.Now()
	req.Status, req.DecidedAt = permissiondomain.RequestAllowed, &now
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockRequests(ctx, req.Owner, req.MachineID); err != nil {
			return err
		}
		if err := r.UpdateRequest(ctx, req); err != nil {
			return err
		}
		e := s.event(req.Owner, eventlogdomain.EventAccessDecided, req.ArtifactID, req.ID, now)
		e.SessionID = req.SessionID
		return rec.add(ctx, e)
	})
}
