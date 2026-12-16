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
	// pending counts senders waiting to enqueue for an owner, so an idle
	// worker can't stop its queue while a catch-up sender still holds it.
	pending map[kernel.OwnerID]int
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
			// Catch-up waits for room in the owner's queue: a dropped event
			// here would be lost once the cursor moves past it.
			if err := d.routeWait(ctx, e); err != nil {
				return err
			}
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
	q := d.queueLocked(ctx, e.Owner)
	select {
	case q <- e:
	default:
		d.s.log.Warn("an account's notifications fell behind; an event was not checked", "event", e.Seq, "kind", e.Kind)
	}
}

// routeWait queues e for its owner and waits until the queue has room. It is
// used for catch-up, where the cursor may not move past an event that was
// not queued.
func (d *dispatcher) routeWait(ctx context.Context, e eventlogdomain.Event) error {
	d.mu.Lock()
	q := d.queueLocked(ctx, e.Owner)
	if d.pending == nil {
		d.pending = map[kernel.OwnerID]int{}
	}
	d.pending[e.Owner]++
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.pending[e.Owner]--
		if d.pending[e.Owner] == 0 {
			delete(d.pending, e.Owner)
		}
		d.mu.Unlock()
	}()
	select {
	case q <- e:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// queueLocked returns owner's queue, starting its worker when needed. The
// caller holds d.mu.
func (d *dispatcher) queueLocked(ctx context.Context, owner kernel.OwnerID) chan eventlogdomain.Event {
	q, ok := d.queues[owner]
	if !ok {
		q = make(chan eventlogdomain.Event, ownerQueue)
		d.queues[owner] = q
		d.wg.Add(1)
		go d.work(ctx, owner, q)
	}
	return q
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
	if len(q) > 0 || d.pending[owner] > 0 {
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
