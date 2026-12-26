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
// that account's notifications.
const (
	// TickEvery is how often Run checks whether quiet hours ended.
	TickEvery = time.Minute
	// HandleTimeout bounds handling one event, all its sends included.
	HandleTimeout = 30 * time.Second
	// SendTimeout bounds one send to one device.
	SendTimeout = 10 * time.Second
	// busQueue is how many events wait between the bus and the owners' queues:
	// room for a few changes at once to artifacts with a hundred people. What
	// is over it is read from the event log.
	busQueue = 1024
	// ownerQueue is how many events wait per owner in memory; newer ones are
	// read back from the event log once those are handled.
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
	d.follow(ctx, bus, bus.Subscribe(busQueue))
}

// dispatcher hands each event to its owner's worker, starting one when
// needed. Every worker stops when Run's ctx ends; Run waits for them.
type dispatcher struct {
	s      *Service
	wg     sync.WaitGroup
	mu     sync.Mutex
	queues map[kernel.OwnerID]chan eventlogdomain.Event
	// missed is what each owner's full queue had no room for (behind.go).
	missed map[kernel.OwnerID]missed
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
			next := bus.Subscribe(busQueue)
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
			d.route(ctx, e) // as a live one, so an owner's events stay in order
			after = e.Seq
		}
		if len(evs) < catchUpPage {
			return nil
		}
	}
	return nil
}

// route queues e for its owner. When the queue is full, or its worker is still
// catching up, the worker reads e from the event log later.
func (d *dispatcher) route(ctx context.Context, e eventlogdomain.Event) {
	if !notifies(e) {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.queueLocked(ctx, e.Owner)
	if m, ok := d.missed[e.Owner]; ok {
		m.upTo = max(m.upTo, e.Seq)
		d.missed[e.Owner] = m
		return
	}
	select {
	case q <- e:
	default:
		if d.missed == nil {
			d.missed = map[kernel.OwnerID]missed{}
		}
		d.missed[e.Owner] = missed{after: e.Seq - 1, upTo: e.Seq}
		d.s.log.Info("an account's notifications fell behind; catching up from the event log", "event", e.Seq)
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

// work handles one owner's events in order, first the queue and then what it
// had no room for, and ends once idle.
func (d *dispatcher) work(ctx context.Context, owner kernel.OwnerID, q chan eventlogdomain.Event) {
	defer d.wg.Done()
	idle := time.NewTimer(idleAfter)
	defer idle.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-q:
			d.handle(ctx, e)
			if len(q) == 0 {
				d.catchUpOwner(ctx, owner)
			}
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
