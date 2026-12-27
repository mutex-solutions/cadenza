package permit

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	checkEvery = time.Second
	leaveLasts = 2 * time.Second // from when the check was sent
	// lookEvery is how often a lease is held against the clocks. Go's timers
	// stand still while the computer sleeps, so one for the whole time left
	// would come too late.
	lookEvery = 100 * time.Millisecond

	endGone = "gone" // the server doesn't know the request
)

var errPaused = errors.New("the server gives no leave now")

type permit struct {
	clock    keyhelper.Clock
	deadline time.Time     // by the time of day
	last     time.Duration // the same moment by Clock.Awake
	sealed   chan []byte
	ended    chan keyhelper.Ending

	mu     sync.Mutex
	until  time.Duration // when the leave ends, by Clock.Awake
	lease  context.Context
	cancel context.CancelFunc
	timer  *time.Timer
}

// Watch asks r every second whether g may go on, until the server ends it or
// ctx does. When ctx ends, Ended says nothing: whoever ended it knows why.
func Watch(ctx context.Context, r keyhelper.Relay, g *keyhelper.Grant, c keyhelper.Clock) keyhelper.Permit {
	p := &permit{
		clock:    c,
		deadline: g.Deadline.Round(0), // without Go's own clock, which doesn't see the day being set
		last:     g.AskedAwake + g.Deadline.Sub(g.Asked),
		sealed:   make(chan []byte, 1),
		ended:    make(chan keyhelper.Ending, 1),
	}
	go p.watch(ctx, r, g.ID, g.Use) // not g: its other fields are still being set
	return p
}

func (p *permit) watch(ctx context.Context, r keyhelper.Relay, id string, use keyhelper.Use) {
	defer p.pause()
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	picked := false // the sealed answer came
	for ctx.Err() == nil {
		uses, status := use.Total()
		sent := p.clock.Awake()
		reply, err := r.Check(ctx, id, uses, status)
		if ctx.Err() != nil { // whoever ended it waits for nothing more
			clear(reply.Sealed)
			return
		}
		if e, over := ending(reply, err, picked); over {
			p.pause()
			p.ended <- e
			close(p.ended)
			return
		}
		switch {
		case err == nil && reply.State == stateLive && p.renew(ctx, sent) && !picked:
			picked = true
			p.sealed <- reply.Sealed
			close(p.sealed)
		default:
			clear(reply.Sealed)
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

// ending is why the server's answer ends the request, if it does. A call that
// failed says nothing: the leave there is runs out by itself.
func ending(reply keyhelper.CheckReply, err error, picked bool) (_ keyhelper.Ending, over bool) {
	switch {
	case errors.Is(err, keyhelper.ErrGone):
		return keyhelper.Ending{Reason: endGone, Closed: true}, true
	case err != nil:
		return keyhelper.Ending{}, false
	case reply.State == stateClosed:
		return keyhelper.Ending{Reason: reply.Result, Closed: true}, true
	case reply.State == stateStopping:
		return keyhelper.Ending{Reason: keywire.EndStop}, true
	case reply.State == stateLive && !picked && len(reply.Sealed) == 0:
		// The server hands the sealed answer over once, and it didn't arrive.
		return keyhelper.Ending{Reason: keywire.EndLost}, true
	}
	return keyhelper.Ending{}, false
}

// renew gives leave for what is left of the time since sent. A lease that has
// run out is not continued: there is a new one.
func (p *permit) renew(ctx context.Context, sent time.Duration) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	lease := p.running()
	p.until = min(sent+leaveLasts, p.last)
	left := p.left()
	if left <= 0 {
		return false
	}
	if lease == nil {
		p.lease, p.cancel = context.WithCancel(ctx)
		p.timer = time.AfterFunc(min(left, lookEvery), p.look)
	}
	return true
}

// left is how long the leave lasts by the clock that ends it first. p.mu is
// held, here and in the next two.
func (p *permit) left() time.Duration {
	return min(p.until-p.clock.Awake(), p.deadline.Sub(p.clock.Now()))
}

// running is the lease, nil when there is none. One that has run out is cut.
func (p *permit) running() context.Context {
	if p.lease != nil && (p.lease.Err() != nil || p.left() <= 0) {
		p.cut()
	}
	return p.lease
}

func (p *permit) cut() {
	if p.lease != nil {
		p.cancel()
		p.timer.Stop()
		p.lease = nil
	}
}

// look cuts the lease on time, also while a check hangs.
func (p *permit) look() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running() != nil {
		p.timer.Reset(min(p.left(), lookEvery))
	}
}

func (p *permit) pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cut()
}

// Allowed is an error while there is no leave.
func (p *permit) Allowed() error {
	_, err := p.Lease()
	return err
}

// Lease lives as long as the leave does without a break.
func (p *permit) Lease() (context.Context, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	lease := p.running()
	if lease == nil {
		return nil, errPaused
	}
	return lease, nil
}

// Sealed gives the sealed answer, once.
func (p *permit) Sealed() <-chan []byte { return p.sealed }

// Ended gives why the server ended the request, once.
func (p *permit) Ended() <-chan keyhelper.Ending { return p.ended }
