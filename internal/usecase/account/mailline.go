package account

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrTryLater is in an error of Mailer.Send when the mail server surely has
// not taken the email and may take it later: it didn't answer, hung up, or
// said so itself.
var ErrTryLater = errors.New("the mail server may take it later")

// ErrMailStopped is an email given up because the server stops.
var ErrMailStopped = errors.New("the server stopped before the email was sent")

// mailPauses are the waits before an email is tried again, together under the
// ten minutes a sign-in code works.
var mailPauses = [...]time.Duration{10 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute}

// MailAsks is how long one look at the database takes at most that decides whether an
// email still goes out: a database that hangs doesn't hold up the server's stop.
const MailAsks = 10 * time.Second

const (
	// mailKeeps is how long after it joined the line an email is tried again.
	mailKeeps = 10 * time.Minute
	// mailPausing is how many emails may wait for another try; one more is
	// given up after its first.
	mailPausing = 256
)

// MailLine sends the emails to one address in the order they joined, and tries
// again when the mail server was away for a moment. Other addresses wait for
// none of them.
type MailLine struct {
	mu      sync.Mutex
	lanes   map[string]*mailLane
	pausing int
}

type mailLane struct {
	last *MailTurn
	// joined is closed when the next email to the address joins.
	joined chan struct{}
}

// MailTurn is one email's place in the line. Send must follow, or those
// behind it wait for ever.
type MailTurn struct {
	line   *MailLine
	lane   *mailLane
	to     string
	before *MailTurn
	until  time.Time
	done   chan struct{}
	// away says that the server stopped while the mail server was away; it is
	// read once done is closed.
	away bool
}

// Join takes the next place for an email to an address.
func (l *MailLine) Join(to string) *MailTurn {
	l.mu.Lock()
	defer l.mu.Unlock()
	lane := l.lanes[to]
	if lane == nil {
		lane = &mailLane{joined: make(chan struct{})}
		if l.lanes == nil {
			l.lanes = map[string]*mailLane{}
		}
		l.lanes[to] = lane
	}
	t := &MailTurn{line: l, lane: lane, to: to, before: lane.last, until: time.Now().Add(mailKeeps), done: make(chan struct{})}
	lane.last = t
	close(lane.joined)
	lane.joined = make(chan struct{})
	return t
}

// Send waits for the turn and calls send until it succeeds, fails for good or
// the pauses are used up. An email that is over is left out; whether it is
// gets asked before each try and when a newer email to the address joins.
// While that can't be told nothing is sent: the email waits for its next try.
// Once ctx ends nothing is tried again.
func (t *MailTurn) Send(ctx context.Context, send func() error, over func() (bool, error)) error {
	defer t.leave()
	if before := t.before; before != nil {
		<-before.done
		t.before = nil
		if before.away && ctx.Err() != nil {
			t.away = true
			return ErrMailStopped
		}
	}
	for try := 0; ; try++ {
		gone, err := over()
		if gone && err == nil {
			return nil
		}
		asked := err == nil
		if asked {
			err = send()
		}
		if asked && !errors.Is(err, ErrTryLater) || try == len(mailPauses) {
			return err
		}
		if !t.pause(ctx, mailPauses[try], over) {
			if ctx.Err() == nil {
				return err
			}
			t.away = true
			return fmt.Errorf("%w: %w", ErrMailStopped, err)
		}
	}
}

// pause waits before the next try; false when there is none.
func (t *MailTurn) pause(ctx context.Context, d time.Duration, over func() (bool, error)) bool {
	l := t.line
	l.mu.Lock()
	if l.pausing == mailPausing || time.Now().Add(d).After(t.until) {
		l.mu.Unlock()
		return false
	}
	l.pausing++
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.pausing--
		l.mu.Unlock()
	}()
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		l.mu.Lock()
		joined := t.lane.joined
		l.mu.Unlock()
		if ctx.Err() != nil {
			return false
		}
		if gone, err := over(); gone && err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return ctx.Err() == nil // both may be there
		case <-joined:
		}
	}
}

func (t *MailTurn) leave() {
	t.line.mu.Lock()
	defer t.line.mu.Unlock()
	if t.lane.last == t {
		delete(t.line.lanes, t.to)
	}
	close(t.done)
}
