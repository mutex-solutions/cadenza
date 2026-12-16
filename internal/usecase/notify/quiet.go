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
// log keeps (they can't be delivered again). One owner's failure does not
// stop the others; their errors are joined.
func (s *Service) Tick(ctx context.Context) error {
	if err := s.repo.PruneClaims(ctx, s.clock.Now().Add(-eventlogdomain.Retention)); err != nil {
		return err
	}
	owners, err := s.repo.HeldOwners(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, owner := range owners {
		if err := s.summarize(ctx, owner); err != nil {
			errs = append(errs, fmt.Errorf("quiet-hours summary for %s: %w", owner, err))
		}
	}
	return errors.Join(errs...)
}

// summarize sends the owner one summary of what quiet hours held back,
// once they are over. The held notifications are claimed before sending so
// only one tick can send; a delivered or pointless send (no device) is
// marked summarized durably, while a failed one returns to held.
func (s *Service) summarize(ctx context.Context, owner kernel.OwnerID) error {
	if !s.beginSummary(owner) {
		return nil
	}
	defer s.endSummary(owner)
	set, err := s.settings(ctx, owner)
	if err != nil || set.QuietAt(s.clock.Now()) {
		return err
	}
	// Finish a previous delivered claim before looking for new held rows:
	// its summary already went out, so it must never be sent again.
	if _, err := s.repo.FinishHeld(ctx, owner); err != nil {
		return err
	}
	n, err := s.repo.CountHeld(ctx, owner)
	if err != nil || n == 0 {
		return err
	}
	claimed, err := s.repo.ClaimHeld(ctx, owner)
	if err != nil || claimed == 0 {
		return err
	}
	out, err := s.sendAll(ctx, owner, summaryMessage(claimed))
	if out.delivered == 0 && (out.attempted > 0 || err != nil) {
		// Nothing reached a device: put the batch back for the next tick.
		return errors.Join(err, s.repo.UnclaimHeld(ctx, owner))
	}
	if _, ferr := s.repo.FinishHeld(ctx, owner); ferr != nil {
		return errors.Join(err, ferr)
	}
	return err
}

func (s *Service) beginSummary(owner kernel.OwnerID) bool {
	s.summariesMu.Lock()
	defer s.summariesMu.Unlock()
	if s.summaries[owner] {
		return false
	}
	s.summaries[owner] = true
	return true
}

func (s *Service) endSummary(owner kernel.OwnerID) {
	s.summariesMu.Lock()
	delete(s.summaries, owner)
	s.summariesMu.Unlock()
}

// summaryMessage says how many notifications quiet hours held back.
func summaryMessage(n int) Message {
	body := "1 notification is waiting in Cadenza."
	if n != 1 {
		body = fmt.Sprintf("%d notifications are waiting in Cadenza.", n)
	}
	return Message{Kind: notifydomain.KindSummary, Title: "While quiet hours were on", Body: body, URL: "/"}
}
