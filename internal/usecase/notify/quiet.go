package notify

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (s *Service) hold(ctx context.Context, owner kernel.OwnerID, msg Message) error {
	return s.repo.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: owner, Kind: msg.Kind, Title: msg.Title,
		Body: msg.logBody(), QuestionID: msg.question, ThreadID: msg.ThreadID, Status: notifydomain.StatusHeld, CreatedAt: s.clock.Now(), About: msg.about})
}

// Tick retries failed questions and sends one summary to each owner whose quiet hours ended with
// notifications held back, and once an hour forgets handled events older than
// the event log keeps (they can't be delivered again). One owner's failure does not
// stop the others; their errors are joined.
func (s *Service) Tick(ctx context.Context) error {
	var retries error
	var pending sync.WaitGroup
	pending.Go(func() { retries = s.retryQuestions(ctx) })
	summaries := s.tickSummaries(ctx)
	pending.Wait()
	return errors.Join(summaries, retries)
}

func (s *Service) tickSummaries(ctx context.Context) error {
	if err := s.pruneClaims(ctx); err != nil {
		return err
	}
	owners, err := s.repo.HeldOwners(ctx)
	if err != nil {
		return err
	}
	errs := make([]error, len(owners))
	var wg sync.WaitGroup
	for i, owner := range owners {
		select {
		case s.summarySlots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return errors.Join(ctx.Err(), errors.Join(errs...))
		}
		wg.Go(func() {
			defer func() { <-s.summarySlots }()
			if err := s.summarize(ctx, owner); err != nil {
				errs[i] = fmt.Errorf("quiet-hours summary for %s: %w", owner, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// The delivery log keeps what was sent about no artifact for a day, and then
// as many as Log shows: more than a failed summary looks back, and nobody
// sees a line go.
const (
	logLines = 100
	logKeeps = 24 * time.Hour
)

// pruneClaims forgets old handled events and old sends about no artifact on
// the first tick of each hour: they wait a day or a month, so clearing them
// each minute is a write for nothing. A failed clearing runs again on the next
// tick.
func (s *Service) pruneClaims(ctx context.Context) error {
	now := s.clock.Now()
	hour := now.Truncate(time.Hour).Unix()
	if s.prunedHour.CompareAndSwap(0, hour) || s.prunedHour.Load() == hour {
		return nil
	}
	if err := s.repo.PruneClaims(ctx, now.Add(-eventlogdomain.Retention)); err != nil {
		return err
	}
	if err := s.repo.PruneNotifications(ctx, now.Add(-logKeeps), logLines); err != nil {
		return err
	}
	s.prunedHour.Store(hour)
	return nil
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
	// Only the claimed rows can enter this summary. Check them together
	// after the claim, including any that arrived since CountHeld.
	dropped, err := s.dropSettled(ctx, owner)
	if err != nil {
		return errors.Join(err, s.repo.UnclaimHeld(ctx, owner))
	}
	if dropped == claimed {
		return nil
	}
	out, err := s.sendSummary(ctx, owner, claimed-dropped, set.Shows)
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

// dropSettled leaves out of the claimed notifications what needs nobody any
// more, and returns how many that were.
func (s *Service) dropSettled(ctx context.Context, owner kernel.OwnerID) (int, error) {
	dropped, err := s.repo.DropClosedClaimed(ctx, owner)
	if err != nil {
		return dropped, err
	}
	left, err := s.repo.ClaimedAbout(ctx, owner)
	if err != nil {
		return dropped, err
	}
	for i := range left {
		// Asked as when it came: what notifies nothing now is not counted.
		_, err := s.describe.Describe(ctx, eventlogdomain.Event{Owner: owner, Kind: left[i].About.Kind, ThreadID: left[i].ThreadID,
			RefID: left[i].About.RefID, SessionID: left[i].About.SessionID})
		if err == nil {
			continue
		}
		if !kernel.Is(err, kernel.KindNotFound) {
			return dropped, err
		}
		gone, err := s.repo.DropClaimed(ctx, owner, left[i].ID)
		if err != nil {
			return dropped, err
		}
		if gone {
			dropped++
		}
	}
	return dropped, nil
}

// stillHeld settles what an earlier summary left behind and counts the rows
// waiting to be claimed.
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
	return s.repo.CountHeld(ctx, owner)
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

// sendSummary sends the summary of the n notifications claimed for it.
func (s *Service) sendSummary(ctx context.Context, owner kernel.OwnerID, n int, shows string) (sendOutcome, error) {
	latest := ""
	if shows != notifydomain.ShowsNothing {
		var err error
		if latest, err = s.latestClaimed(ctx, owner); err != nil {
			return sendOutcome{}, err
		}
		if shows == notifydomain.ShowsWho && !namesOnlyKnown(latest) {
			latest = "" // held back while everything showed, or by an older server
		}
	}
	return s.sendAll(ctx, owner, summaryMessage(n, latest))
}

// latestClaimed is the title of the newest notification in the summary: who did
// what and where, never the words of an artifact. "" when it is too far back.
func (s *Service) latestClaimed(ctx context.Context, owner kernel.OwnerID) (string, error) {
	rows, err := s.repo.ListNotifications(ctx, owner, logLines)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if r.Status == notifydomain.StatusSummarizing {
			return r.Title, nil
		}
	}
	return "", nil
}

// summaryMessage counts what quiet hours held back, and says the latest of it
// unless that is "".
func summaryMessage(n int, latest string) Message {
	body := "1 notification is waiting in Cadenza."
	if n != 1 {
		body = fmt.Sprintf("%d notifications are waiting in Cadenza.", n)
	}
	if latest != "" {
		body = latest + "."
		if n > 1 {
			body = fmt.Sprintf("%s, and %d more.", latest, n-1)
		}
	}
	return Message{Kind: notifydomain.KindSummary, Title: "While quiet hours were on", Body: body, URL: "/", Titled: latest != ""}
}
