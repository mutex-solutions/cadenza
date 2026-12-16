package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// NeedsYou counts the artifacts waiting for the owner: the number on app
// icons and in notifications (badge counts, ADR-0016).
func (s *Service) NeedsYou(ctx context.Context, owner kernel.OwnerID) (int, error) {
	rows, err := s.store.LibraryCounts(ctx, owner, Filter{Now: kernel.Millis(s.clock.Now())})
	if err != nil {
		return 0, err
	}
	return FoldCounts(rows).NeedsYou, nil
}
