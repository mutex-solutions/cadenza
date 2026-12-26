package access

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// outboxSize is how many sign-in emails may wait to be sent; mailWorkers
// send them, so one slow mail server doesn't hold up every email.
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
}

type queuedMail struct {
	cause   tracework.Cause
	m       Mail
	deliver bool
	// until is when the code in it stops working: later it isn't sent.
	until time.Time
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

// RunMail sends queued sign-in emails until ctx ends, with mailWorkers
// senders; failed hears of each email that could not be sent (the person
// asks for a new one). An email whose code expired while it waited, or still
// queued when ctx ends, is not sent.
func (s *Signin) RunMail(ctx context.Context, failed func(error)) {
	s.out.running.Store(true)
	defer s.out.running.Store(false)
	var wg sync.WaitGroup
	for range mailWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.sendQueued(ctx, failed)
		}()
	}
	wg.Wait()
}

func (s *Signin) sendQueued(ctx context.Context, failed func(error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case q := <-s.out.queue:
			<-s.out.places
			if !q.deliver || !s.d.Clock.Now().Before(q.until) {
				continue
			}
			job, end := tracework.Linked(ctx, "job.mail", q.cause)
			err := s.d.Mailer.Send(job, q.m)
			end()
			if err != nil && failed != nil {
				failed(err)
			}
		}
	}
}

// mail sends m in the place p took, or, when deliver is false, goes through
// the same motions without sending anything.
func (s *Signin) mail(ctx context.Context, p outboxPlace, m Mail, deliver bool, until time.Time) error {
	if !p.held {
		if !deliver {
			return nil
		}
		return s.d.Mailer.Send(ctx, m)
	}
	// The place taken guarantees room: this never blocks.
	s.out.queue <- queuedMail{cause: tracework.Capture(ctx), m: m, deliver: deliver, until: until}
	return nil
}
