package legal

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// counterLinkAfter is how long the reporter's link to a counter-notice opens
// it once the report is decided.
const counterLinkAfter = 30 * 24 * time.Hour

// passOn emails the reporter a link to r's counter-notice and reports whether
// it went out. The notice stands either way; the log and the report say so.
func (s *Service) passOn(ctx context.Context, r Report) bool {
	if r.Email == "" || (s.d.Public != nil && !s.d.Public()) {
		return false
	}
	secret := kernel.NewSecret("")
	link := CounterLink{Hash: kernel.HashSecret(secret), SenderShown: r.Counter.SenderShown}
	err := s.d.Store.SaveCounterLink(ctx, r.ID, link)
	sent := false
	if err == nil {
		sent, err = s.d.Notify.CounterLink(ctx, r, secret)
	}
	if err == nil && sent {
		link.Sent = true
		err = s.d.Store.SaveCounterLink(ctx, r.ID, link)
	}
	if err != nil {
		s.d.Log.ErrorContext(ctx, "emailing the reporter about a counter-notice failed", "report", r.ID, "err", err)
	}
	return sent
}

// endCounterLink ends the link to a counter-notice that was set aside.
func (s *Service) endCounterLink(ctx context.Context, report string) {
	if err := s.d.Store.SaveCounterLink(ctx, report, CounterLink{}); err != nil {
		s.d.Log.ErrorContext(ctx, "ending the link to a counter-notice failed", "report", report, "err", err)
	}
}

// CounterNotice is the report whose counter-notice the link with this secret
// opens. The error has ReasonExpired once that is over: the report was decided
// a while ago, or the notice was set aside.
func (s *Service) CounterNotice(ctx context.Context, secret string) (*Report, error) {
	id, current, err := s.d.Store.CounterLinkReport(ctx, kernel.HashSecret(secret))
	if err != nil {
		return nil, err
	}
	r, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	decided := r.Status == ReportRestored || r.Status == ReportUpheld
	open := r.Status == ReportCountered || decided && s.d.Clock.Now().Before(r.DecidedAt.Add(counterLinkAfter))
	if !current || !open || r.Counter == nil {
		return nil, kernel.NotFound("this link is no longer active").WithReason(kernel.ReasonExpired)
	}
	return r, nil
}
