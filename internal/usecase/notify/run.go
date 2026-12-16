package notify

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Run timings and sizes. Each owner's events are handled in that owner's
// own queue, so one account's slow or hostile push endpoint delays only
// that account's notifications (H7).
const (
	// TickEvery is how often Run checks whether quiet hours ended.
	TickEvery = time.Minute
	// HandleTimeout bounds handling one event, all its sends included.
	HandleTimeout = 30 * time.Second
	// SendTimeout bounds one send to one device.
	SendTimeout = 10 * time.Second
	// ownerQueue is how many events wait per owner before newer ones are dropped.
	ownerQueue = 64
	// idleAfter ends an owner's worker after this long without events.
	idleAfter = time.Minute
)

// catchUpPage is how many stored events one catch-up read fetches.
const catchUpPage = 500

// Run handles events from the bus until ctx ends, one queue per owner, and
// checks quiet hours every TickEvery. Sends happen off the request that
// caused the event, so a slow provider never blocks it.
func (s *Service) Run(ctx context.Context, bus *eventlog.Bus) {
	d := &dispatcher{s: s, queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	defer d.wg.Wait()
	d.wg.Add(1)
	go d.tick(ctx)
	d.follow(ctx, bus, bus.Subscribe(256))
}

// dispatcher hands each event to its owner's worker, starting one when
// needed. Every worker stops when Run's ctx ends; Run waits for them.
type dispatcher struct {
	s      *Service
	wg     sync.WaitGroup
	mu     sync.Mutex
	queues map[kernel.OwnerID]chan eventlogdomain.Event
}

// follow routes live events from sub, and when sub lags resubscribes and
// catches up from the event log so no committed event is lost.
func (d *dispatcher) follow(ctx context.Context, bus *eventlog.Bus, sub *eventlog.Subscription) {
	defer sub.Close()
	after := sub.From
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Lagged:
			d.s.log.Warn("notifications fell behind; catching up from the event log")
			next := bus.Subscribe(256)
			for {
				err := d.catchUp(ctx, after, next.From)
				if err == nil {
					break
				}
				if ctx.Err() != nil {
					next.Close()
					return
				}
				d.s.log.Warn("notification catch-up failed; retrying", "error", err)
				select {
				case <-ctx.Done():
					next.Close()
					return
				case <-time.After(time.Second):
				}
			}
			after = next.From
			sub.Close()
			sub = next
		case e := <-sub.C:
			d.route(ctx, e)
			if e.Seq > after {
				after = e.Seq
			}
		}
	}
}

// catchUp handles every stored event after after, up to upTo.
func (d *dispatcher) catchUp(ctx context.Context, after, upTo int64) error {
	if d.s.events == nil {
		return nil
	}
	for after < upTo {
		if err := ctx.Err(); err != nil {
			return err
		}
		evs, err := d.s.events.ListEventsAfter(ctx, after, catchUpPage)
		if err != nil {
			return err
		}
		if len(evs) == 0 {
			return nil
		}
		for _, e := range evs {
			if e.Seq > upTo {
				return nil
			}
			d.route(ctx, e)
			after = e.Seq
		}
		if len(evs) < catchUpPage {
			return nil
		}
	}
	return nil
}

// route queues e for its owner; a full queue drops it, for that owner only.
func (d *dispatcher) route(ctx context.Context, e eventlogdomain.Event) {
	d.mu.Lock()
	defer d.mu.Unlock()
	q, ok := d.queues[e.Owner]
	if !ok {
		q = make(chan eventlogdomain.Event, ownerQueue)
		d.queues[e.Owner] = q
		d.wg.Add(1)
		go d.work(ctx, e.Owner, q)
	}
	select {
	case q <- e:
	default:
		d.s.log.Warn("an account's notifications fell behind; an event was not checked", "event", e.Seq, "kind", e.Kind)
	}
}

// work handles one owner's events in order, and ends once idle.
func (d *dispatcher) work(ctx context.Context, owner kernel.OwnerID, q chan eventlogdomain.Event) {
	defer d.wg.Done()
	idle := time.NewTimer(idleAfter)
	defer idle.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-q:
			hctx, cancel := context.WithTimeout(ctx, HandleTimeout)
			if err := d.s.Handle(hctx, e); err != nil {
				d.s.log.Warn("notification handling failed", "event", e.Seq, "kind", e.Kind, "error", err)
			}
			cancel()
			idle.Reset(idleAfter)
		case <-idle.C:
			if d.stopIdle(owner, q) {
				return
			}
			idle.Reset(idleAfter)
		}
	}
}

// stopIdle forgets owner's queue if nothing is waiting in it; route takes
// the same lock, so no event can slip in between.
func (d *dispatcher) stopIdle(owner kernel.OwnerID, q chan eventlogdomain.Event) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(q) > 0 {
		return false
	}
	delete(d.queues, owner)
	return true
}

// tick checks quiet hours every TickEvery until ctx ends.
func (d *dispatcher) tick(ctx context.Context) {
	defer d.wg.Done()
	t := time.NewTicker(TickEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := d.s.Tick(ctx); err != nil {
				d.s.log.Warn("quiet hours check failed", "error", err)
			}
		}
	}
}
