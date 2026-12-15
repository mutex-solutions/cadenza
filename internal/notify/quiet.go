package notify

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// TickEvery is how often Run checks whether quiet hours ended.
const TickEvery = time.Minute

// hold logs a notification quiet hours keep back, for the summary.
func (s *Service) hold(ctx context.Context, owner kernel.OwnerID, msg Message) error {
	return s.repo.CreateNotification(ctx, &Entry{ID: kernel.NewID("n"), Owner: owner, Kind: msg.Kind, Title: msg.Title, Body: msg.Body,
		ThreadID: msg.ThreadID, Status: StatusHeld, CreatedAt: s.clock.Now()})
}

// Tick sends one summary to each owner whose quiet hours ended with
// notifications held back, and forgets handled events older than the event
// log keeps (they can't be delivered again).
func (s *Service) Tick(ctx context.Context) error {
	if err := s.repo.PruneClaims(ctx, s.clock.Now().Add(-eventlog.Retention)); err != nil {
		return err
	}
	owners, err := s.repo.HeldOwners(ctx)
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if err := s.summarize(ctx, owner); err != nil {
			return err
		}
	}
	return nil
}

// summarize sends the owner one summary of what quiet hours held back,
// once they are over.
func (s *Service) summarize(ctx context.Context, owner kernel.OwnerID) error {
	set, err := s.settings(ctx, owner)
	if err != nil || set.QuietAt(s.clock.Now()) {
		return err
	}
	n, err := s.repo.ReleaseHeld(ctx, owner)
	if err != nil || n == 0 {
		return err
	}
	_, err = s.sendAll(ctx, owner, summaryMessage(n))
	return err
}

// summaryMessage says how many notifications quiet hours held back.
func summaryMessage(n int) Message {
	body := "1 notification is waiting in Cadenza."
	if n != 1 {
		body = fmt.Sprintf("%d notifications are waiting in Cadenza.", n)
	}
	return Message{Kind: spec.NotifySummary, Title: "While quiet hours were on", Body: body, URL: "/"}
}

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
