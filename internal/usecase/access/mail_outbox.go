package access

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// outboxSize is how many sign-in emails may wait for their first try;
// mailWorkers go out at once, so one slow mail server doesn't hold up every
// email.
const (
	outboxSize  = 256
	mailWorkers = 4
)

// outbox sends sign-in and setup emails off the request while RunMail runs,
// so a request for an address that gets no email answers like one that
// does: both take a place, and the one for nobody is dropped by the sender.
// A place is taken before the attempt is stored, so a full outbox refuses
// before anything changes. Without RunMail (tests, commands) email is sent
// in the request.
type outbox struct {
	running atomic.Bool
	places  chan struct{}
	queue   chan queuedMail
	// line keeps the emails to one address in their order and tries them again.
	line account.MailLine
}

type queuedMail struct {
	cause   tracework.Cause
	m       Mail
	deliver bool
	// until is when the code in it stops working: later it isn't sent.
	until time.Time
	// attempt is the code's attempt (its stored hash), "" for an email without
	// one: once the attempt ended the email isn't sent.
	attempt string
	// still is emailAttempt.still.
	still func(context.Context, Repo) error
}

// outboxPlace is a place taken in the outbox; release gives it back unused.
type outboxPlace struct {
	o    *outbox
	held bool
}

func newOutbox() *outbox {
	return &outbox{places: make(chan struct{}, outboxSize), queue: make(chan queuedMail, outboxSize)}
}

// reserve takes a place for one email, or refuses the same way for every
// address when the outbox is full.
func (o *outbox) reserve() (outboxPlace, error) {
	if !o.running.Load() {
		return outboxPlace{o: o}, nil
	}
	select {
	case o.places <- struct{}{}:
		return outboxPlace{o: o, held: true}, nil
	default:
		return outboxPlace{}, kernel.Unavailable("this server is sending too many emails right now").WithFix("try again in a minute")
	}
}

func (p outboxPlace) release() {
	if p.held {
		<-p.o.places
	}
}

// RunMail sends queued sign-in emails until ctx ends, mailWorkers at once and
// those to one address one after the other. An email that meets a mail server
// that is away is tried again while its code works; failed hears of each one
// given up (the person asks for a new one). An email whose code ended or was
// replaced while it waited, or wouldn't be sent now, is not sent. unsent is how
// many others were still waiting when ctx ended.
func (s *Signin) RunMail(ctx context.Context, failed func(error)) (unsent int) {
	s.out.running.Store(true)
	defer s.out.running.Store(false)
	var sending sync.WaitGroup
	var left atomic.Int64
	workers := make(chan struct{}, mailWorkers)
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case q := <-s.out.queue:
			turn := s.out.line.Join(q.m.To)
			sending.Go(func() {
				err := s.sendQueued(ctx, q, turn, workers)
				switch {
				case errors.Is(err, account.ErrMailStopped):
					if q.deliver {
						left.Add(1)
					}
				case err != nil && failed != nil:
					failed(err)
				}
			})
		}
	}
	sending.Wait()
	var away error // one that can't be asked isn't asked for each of them
	for {
		select {
		case q := <-s.out.queue:
			<-s.out.places
			over := !q.deliver
			if q.deliver && away == nil {
				over, away = s.mailOver(ctx, q)
			}
			if !over {
				left.Add(1)
			}
		default:
			return int(left.Load())
		}
	}
}

// sendQueued sends q in its turn. Its place is free again at the first try,
// and one for nobody goes the same way until there.
func (s *Signin) sendQueued(ctx context.Context, q queuedMail, turn *account.MailTurn, workers chan struct{}) error {
	free := sync.OnceFunc(func() { <-s.out.places })
	defer free()
	return turn.Send(ctx, func() error {
		select {
		case workers <- struct{}{}:
			defer func() { <-workers }()
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			return account.ErrMailStopped
		}
		free()
		if !q.deliver {
			return nil
		}
		// Asked again: it may have waited for a worker.
		if over, err := s.mailOver(ctx, q); err != nil {
			return errors.Join(account.ErrTryLater, err)
		} else if over {
			return nil
		}
		job, end := tracework.Linked(ctx, "job.mail", q.cause)
		defer end()
		return s.d.Mailer.Send(job, q.m)
	}, func() (bool, error) {
		if !q.deliver {
			return false, nil
		}
		over, err := s.mailOver(ctx, q)
		if err != nil {
			free() // it may wait for minutes
		}
		return over, err
	})
}

// mailOver reports whether what q says no longer holds: its time is up, its
// code ended or was replaced by a newer one, or one asked for now wouldn't be
// sent. An error says that it can't be told.
func (s *Signin) mailOver(ctx context.Context, q queuedMail) (over bool, err error) {
	if !s.d.Clock.Now().Before(q.until) {
		return true, nil
	}
	if q.attempt == "" {
		return false, nil
	}
	ctx, end := context.WithTimeout(context.WithoutCancel(ctx), account.MailAsks)
	defer end()
	err = s.d.Store.InRead(ctx, func(r Repo) error {
		live, err := r.EmailCodeLive(ctx, q.attempt)
		if err != nil || !live {
			over = err == nil
			return err
		}
		err = q.still(ctx, r)
		over = kernel.Is(err, kernel.KindForbidden) || kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindConflict)
		if over {
			return nil
		}
		return err
	})
	return over, err
}

// mail sends q in the place p took, or, when it isn't to be delivered, goes
// through the same motions without sending anything.
func (s *Signin) mail(ctx context.Context, p outboxPlace, q queuedMail) error {
	if !p.held {
		if !q.deliver {
			return nil
		}
		return s.d.Mailer.Send(ctx, q.m)
	}
	q.cause = tracework.Capture(ctx)
	// The place taken guarantees room: this never blocks.
	s.out.queue <- q
	return nil
}
