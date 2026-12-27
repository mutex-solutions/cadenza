package notify

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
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
func (s *Service) Run(ctx context.Context, bus *eventlog.Bus, settings Settings) {
	d := &dispatcher{s: s, settings: settings, queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	d.wg.Add(1)
	go d.tick(ctx)
	d.follow(ctx, bus, bus.Subscribe(busQueue))
}

// dispatcher hands each event to its owner's worker, starting one when
// needed. Every worker stops when Run's ctx ends; Run waits for them.
type dispatcher struct {
	s        *Service
	settings Settings
	wg       sync.WaitGroup
	mu       sync.Mutex
	queues   map[kernel.OwnerID]chan eventlogdomain.Event
	// missed is what each owner's full queue had no room for (behind.go).
	missed map[kernel.OwnerID]missed
	rewind int64 // first delayed post not handled before shutdown
}

// follow routes live events from sub, and when sub lags resubscribes and
// catches up from the event log so no committed event is lost.
func (d *dispatcher) follow(ctx context.Context, bus *eventlog.Bus, sub *eventlog.Subscription) {
	after, loaded := d.resume(ctx, sub.From)
	defer func() {
		sub.Close()
		d.wg.Wait()
		if loaded {
			d.savePosition(ctx, after)
		}
	}()
	for loaded && ctx.Err() == nil {
		if after < sub.From {
			if !d.retry(ctx, func() error { return d.catchUp(ctx, after, sub.From) }) {
				return
			}
			after = sub.From
		}
		select {
		case <-ctx.Done():
			return
		case <-sub.Lagged:
			d.s.log.WarnContext(ctx, "notifications fell behind; catching up from the event log")
			next := bus.Subscribe(busQueue)
			sub.Close()
			sub = next
		case e := <-sub.C:
			d.route(ctx, e)
			after = max(after, e.Seq)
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
	if !d.s.notifies(e) {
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
		d.s.log.InfoContext(ctx, "an account's notifications fell behind; catching up from the event log", "event", e.Seq)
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
	// Do not sleep in front of a question. Leave recent posts unclaimed
	// until their grace ends, then describe them against current state.
	var pending []eventlogdomain.Event
	var due <-chan time.Time
	defer func() {
		if len(pending) != 0 {
			d.rememberPost(pending[0].Seq)
		}
	}()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-due:
			d.handle(ctx, pending[0])
			pending = pending[1:]
			due = nil
		case e := <-q:
			if e.Kind == eventlogdomain.EventPostAdded && len(pending) < ownerQueue && d.s.clock.Now().Sub(e.At) < library.PostGrace {
				pending = append(pending, e)
			} else {
				d.handle(ctx, e)
			}
			if len(q) == 0 {
				d.catchUpOwner(ctx, owner)
			}
			idle.Reset(idleAfter)
		case <-idle.C:
			if len(pending) == 0 && d.stopIdle(owner, q) {
				return
			}
			idle.Reset(idleAfter)
		}
		if due == nil && len(pending) > 0 {
			due = time.After(library.PostGrace - d.s.clock.Now().Sub(pending[0].At))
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
				d.s.log.WarnContext(ctx, "quiet hours check failed", "error", err)
			}
		}
	}
}
