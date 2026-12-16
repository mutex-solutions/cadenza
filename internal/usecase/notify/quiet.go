package notify

import (
	"context"
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// hold logs a notification quiet hours keep back, for the summary.
func (s *Service) hold(ctx context.Context, owner kernel.OwnerID, msg Message) error {
	return s.repo.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: owner, Kind: msg.Kind, Title: msg.Title,
		Body: msg.Body, ThreadID: msg.ThreadID, Status: notifydomain.StatusHeld, CreatedAt: s.clock.Now()})
}

// Tick sends one summary to each owner whose quiet hours ended with
// notifications held back, and forgets handled events older than the event
// log keeps (they can't be delivered again).
func (s *Service) Tick(ctx context.Context) error {
	if err := s.repo.PruneClaims(ctx, s.clock.Now().Add(-eventlogdomain.Retention)); err != nil {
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
// once they are over. The held notifications stay held until at least one
// device got the summary, so a failed send is tried again next tick.
func (s *Service) summarize(ctx context.Context, owner kernel.OwnerID) error {
	set, err := s.settings(ctx, owner)
	if err != nil || set.QuietAt(s.clock.Now()) {
		return err
	}
	n, err := s.repo.CountHeld(ctx, owner)
	if err != nil || n == 0 {
		return err
	}
	sent, err := s.sendAll(ctx, owner, summaryMessage(n))
	if sent == 0 {
		return err
	}
	if _, rerr := s.repo.ReleaseHeld(ctx, owner); rerr != nil {
		return errors.Join(err, rerr)
	}
	return err
}

// summaryMessage says how many notifications quiet hours held back.
func summaryMessage(n int) Message {
	body := "1 notification is waiting in Cadenza."
	if n != 1 {
		body = fmt.Sprintf("%d notifications are waiting in Cadenza.", n)
	}
	return Message{Kind: notifydomain.KindSummary, Title: "While quiet hours were on", Body: body, URL: "/"}
}
