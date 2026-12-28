package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// LetIn stores p and stops Keep up to date in one transaction, as whatever
// makes somebody able to edit does; then says how the transaction ends.
func (s *Service) LetIn(ctx context.Context, p SharePerson, then error) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, p.Owner); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, p.Owner, p.ArtifactID); err != nil {
			return err
		}
		if err := r.SaveSharePerson(ctx, p); err != nil {
			return err
		}
		if err := pauseSync(ctx, r, rec, p.Owner, p.ArtifactID, s.d.Clock.Now()); err != nil {
			return err
		}
		return then
	})
}

// UseClock gives the service another clock, for a test in which time goes on
// between two looks at it.
func (s *Service) UseClock(c kernel.Clock) { s.d.Clock = c }
