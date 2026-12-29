package notify

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Only definite failures leave a ticket, one per device. A minute tick
// takes each ticket once, even when two ticks overlap or the server restarts.
const questionRetries = 3

// One round of retries leaves room for every account and for the next round:
// what it doesn't reach keeps its ticket.
const (
	// retriesPerOwner is two questions on every device an account may have.
	retriesPerOwner = 2 * MaxDevices
	// retryRound is how long a round starts sends; the last ones may then
	// take HandleTimeout.
	retryRound = 25 * time.Second
	// retryFor is how long after it was asked a question is still sent again.
	retryFor = 10 * time.Minute
)

func (s *Service) retryQuestions(ctx context.Context) error {
	// Old ones first, so that a round never sorts more than ten minutes of them.
	if err := s.repo.EndQuestionRetries(ctx, s.clock.Now().Add(-retryFor)); err != nil {
		return err
	}
	rows, err := s.repo.PendingQuestionRetries(ctx, s.clock.Now().Add(-15*time.Second), retriesPerOwner)
	if err != nil {
		return err
	}
	round, end := context.WithTimeout(ctx, retryRound)
	defer end()
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	errs := make([]error, len(rows))
	for i := range rows {
		select {
		case slots <- struct{}{}:
		case <-round.Done():
		}
		if round.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			errs[i] = s.retryQuestion(ctx, rows[i])
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *Service) retryQuestion(ctx context.Context, r notifydomain.Entry) error {
	// As with the initial event claim, finish a claimed send during shutdown.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), HandleTimeout)
	defer cancel()
	ok, err := s.repo.TakeQuestionRetry(ctx, r.ID)
	if err != nil || !ok || s.clock.Now().Sub(r.CreatedAt) > retryFor {
		return err
	}
	return s.retryClaimed(ctx, r)
}

func (s *Service) retryClaimed(ctx context.Context, r notifydomain.Entry) error {
	e := eventlogdomain.Event{Owner: r.Owner, Kind: eventlogdomain.EventQuestionAsked, ThreadID: r.ThreadID, RefID: r.QuestionID}
	n, ok, err := s.compose(ctx, e)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil || !ok {
		return err
	}
	set, err := s.settings(ctx, r.Owner)
	if err != nil || !set.Wants(n.kind) || set.QuietAt(s.clock.Now()) {
		return err
	}
	msg := n.message(set.Shows)
	msg.question, msg.attempt, msg.due = r.QuestionID, r.Attempt, r.DueAt
	if msg.Badge, err = s.counter.NeedsYou(ctx, r.Owner); err != nil {
		return err
	}
	_, err = s.sendDevice(ctx, r.Owner, r.DeviceID, msg)
	return err
}

func (msg Message) retryable(out oneSend) bool {
	return msg.question != "" && !out.unknown && msg.attempt < questionRetries
}
