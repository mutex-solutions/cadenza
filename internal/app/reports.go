// Emails about new reports while the server runs, and what accounts deleted by
// older versions left behind.

package app

import (
	"cmp"
	"context"
	"time"
)

// removeLeftKeys removes, before the server listens, the machines and keys of
// accounts that were deleted: older versions could leave some behind. It finds
// none on every later start.
func (s *Server) removeLeftKeys(ctx context.Context) {
	machines, hostKeys, err := s.store.Access().DeleteKeysWithoutAccount(ctx)
	if machines > 0 || hostKeys > 0 {
		s.log.Info("removed machines and keys whose account no longer exists", "machines", machines, "host_keys", hostKeys)
	}
	if err != nil {
		s.log.Warn("removing machines and keys whose account no longer exists failed", "error", err)
	}
}

// mailReports sends the gathered emails about new reports when they are due.
func (s *Server) mailReports(ctx context.Context) {
	t := time.NewTicker(cmp.Or(s.reportMailEvery, time.Minute))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.legal.MailWaiting(ctx)
		}
	}
}

// finishReportMail tells about the reports still waiting once no request can
// add another.
func (s *Server) finishReportMail(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	s.legal.FinishMail(ctx)
}
