package notify

import (
	"context"
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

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
// only one tick can send. A claim that never sent is unclaimed for retry;
// a sent summary (or one with no device) is marked delivered before it is
// finalized, so a crash after claiming cannot lose notifications. Delivery
// is at least once: a crash after a provider accepted the summary but
// before it was marked delivered is sent again on the next tick.
func (s *Service) summarize(ctx context.Context, owner kernel.OwnerID) error {
	if !s.beginSummary(owner) {
		return nil
	}
	defer s.endSummary(owner)
	set, err := s.settings(ctx, owner)
	if err != nil || set.QuietAt(s.clock.Now()) {
		return err
	}
	n, err := s.stillHeld(ctx, owner)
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
	// The summary reached a device (or there was no device): record that
	// before finalizing, so a failed finalize is retried as finalization
	// rather than as another send.
	if _, derr := s.repo.DeliverHeld(ctx, owner); derr != nil {
		return errors.Join(err, derr)
	}
	if _, ferr := s.repo.FinishHeld(ctx, owner); ferr != nil {
		return errors.Join(err, ferr)
	}
	return err
}

// stillHeld settles what an earlier summary left behind and counts what quiet
// hours hold back that owner may still see.
func (s *Service) stillHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	// Finish a previous delivered claim before looking for new held rows:
	// its summary already went out, so it is finalized rather than sent
	// again. A claim still summarizing was interrupted before sending: put
	// it back to held.
	if _, err := s.repo.FinishHeld(ctx, owner); err != nil {
		return 0, err
	}
	if err := s.repo.UnclaimHeld(ctx, owner); err != nil {
		return 0, err
	}
	if err := s.dropClosed(ctx, owner); err != nil {
		return 0, err
	}
	return s.repo.CountHeld(ctx, owner)
}

// dropClosed forgets what quiet hours held back about other people's artifacts
// that owner can't open any more: the summary doesn't count it.
func (s *Service) dropClosed(ctx context.Context, owner kernel.OwnerID) error {
	ids, err := s.repo.HeldOfOthers(ctx, owner)
	if err != nil {
		return err
	}
	for _, id := range ids {
		opens, err := s.describe.Opens(ctx, owner, id)
		if err != nil {
			return err
		}
		if opens {
			continue
		}
		if err := s.repo.DropHeld(ctx, owner, id); err != nil {
			return err
		}
	}
	return nil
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

func summaryMessage(n int) Message {
	body := "1 notification is waiting in Cadenza."
	if n != 1 {
		body = fmt.Sprintf("%d notifications are waiting in Cadenza.", n)
	}
	return Message{Kind: notifydomain.KindSummary, Title: "While quiet hours were on", Body: body, URL: "/"}
}
