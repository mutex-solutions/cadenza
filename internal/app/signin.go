package app

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// cleanStepsEvery is how often expired sign-in steps are deleted.
const cleanStepsEvery = time.Hour

// cleanSteps deletes expired sign-in steps every hour until ctx ends.
func (s *Server) cleanSteps(ctx context.Context, sg *access.Signin) {
	t := time.NewTicker(cleanStepsEvery)
	defer t.Stop()
	for {
		if _, err := sg.CleanSteps(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("deleting expired sign-in steps failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
