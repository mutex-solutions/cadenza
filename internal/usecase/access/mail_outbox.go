package access

import (
	"context"
	"sync/atomic"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// outboxSize is how many sign-in emails may wait to be sent.
const outboxSize = 256

// outbox sends sign-in and setup emails off the request while RunMail runs,
// so a request for an address that gets no email answers like one that
// does: both queue a message, and the one for nobody is dropped by the
// sender. Without RunMail (tests, commands) email is sent in the request.
type outbox struct {
	running atomic.Bool
	queue   chan queuedMail
}

type queuedMail struct {
	m       Mail
	deliver bool
}

func newOutbox() *outbox { return &outbox{queue: make(chan queuedMail, outboxSize)} }

// RunMail sends queued sign-in emails until ctx ends; failed hears of each
// email that could not be sent (the person asks for a new one). Emails still
// queued when ctx ends are not sent.
func (s *Signin) RunMail(ctx context.Context, failed func(error)) {
	s.out.running.Store(true)
	defer s.out.running.Store(false)
	for {
		select {
		case <-ctx.Done():
			return
		case q := <-s.out.queue:
			if !q.deliver {
				continue
			}
			if err := s.d.Mailer.Send(ctx, q.m); err != nil && failed != nil {
				failed(err)
			}
		}
	}
}

// mail sends m, or, when deliver is false, goes through the same motions
// without sending anything.
func (s *Signin) mail(ctx context.Context, m Mail, deliver bool) error {
	if !s.out.running.Load() {
		if !deliver {
			return nil
		}
		return s.d.Mailer.Send(ctx, m)
	}
	select {
	case s.out.queue <- queuedMail{m: m, deliver: deliver}:
		return nil
	default:
		return kernel.Unavailable("this server is sending too many emails right now").WithFix("try again in a minute")
	}
}
