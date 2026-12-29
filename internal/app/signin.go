package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const cleanStepsEvery = time.Hour

// cleanSteps deletes expired sign-in steps, and agent sessions nobody used
// for long, every hour until ctx ends.
func (s *Server) cleanSteps(ctx context.Context, sg *access.Signin, agents *access.Service) {
	t := time.NewTicker(cleanStepsEvery)
	defer t.Stop()
	for {
		if _, err := sg.CleanSteps(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("deleting expired sign-in steps failed", "error", err)
		}
		if _, err := agents.CleanSessions(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("deleting unused agent sessions failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// warnAppSignupsAddress says that people at one address get no sign-up code
// from the phone app for now, and what makes a whole server look like one
// address.
func warnAppSignupsAddress(log *slog.Logger) {
	log.Warn("one address used its hour's sign-ups from the phone app; more from it get no code until the hour is over. "+
		"If a reverse proxy sits in front of this server, name it in CADENZA_TRUSTED_PROXIES, or everybody shares its address",
		"per_address", access.AppSignupsPerAddress)
}
