package notify

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// TickEvery is how often Run checks whether quiet hours ended.
const TickEvery = time.Minute

// Run handles events from the bus until ctx ends, and checks quiet hours
// every TickEvery. Sends happen one at a time so a slow provider never
// blocks the request that caused the event.
func (s *Service) Run(ctx context.Context, bus *eventlog.Bus) {
	tick := time.NewTicker(TickEvery)
	defer tick.Stop()
	for ctx.Err() == nil {
		sub := bus.Subscribe(256)
		s.consume(ctx, sub, tick.C)
		sub.Close()
	}
}

func (s *Service) consume(ctx context.Context, sub *eventlog.Subscription, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Lagged:
			s.log.Warn("notifications fell behind; some events were not checked")
			return
		case <-tick:
			if err := s.Tick(ctx); err != nil {
				s.log.Warn("quiet hours check failed", "error", err)
			}
		case e := <-sub.C:
			hctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := s.Handle(hctx, e); err != nil {
				s.log.Warn("notification handling failed", "event", e.Seq, "kind", e.Kind, "error", err)
			}
			cancel()
		}
	}
}
