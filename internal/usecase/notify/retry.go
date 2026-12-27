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

func (s *Service) retryQuestions(ctx context.Context) error {
	rows, err := s.repo.PendingQuestionRetries(ctx, s.clock.Now().Add(-15*time.Second))
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	errs := make([]error, len(rows))
	for i := range rows {
		slots <- struct{}{}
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
	if err != nil || !ok || s.clock.Now().Sub(r.CreatedAt) > 10*time.Minute {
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
	d, err := s.repo.GetDevice(ctx, r.Owner, r.DeviceID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil || d.DisabledAt != nil {
		return err
	}
	msg := n.message(set.PrivateTitles)
	msg.question, msg.attempt = r.QuestionID, r.Attempt
	if msg.Badge, err = s.counter.NeedsYou(ctx, r.Owner); err != nil {
		return err
	}
	_, err = s.sendDevice(ctx, d, msg)
	return err
}

func (msg Message) retryable(out oneSend) bool {
	return msg.question != "" && !out.unknown && msg.attempt < questionRetries
}
