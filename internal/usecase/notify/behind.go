package notify

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// missed is the stretch of the event log an owner's full queue had no room
// for: the events after the first number, up to the second.
type missed struct{ after, upTo int64 }

// catchUpOwner handles what owner's queue had no room for, read back from the
// event log, so many events at once cost memory for none of them and are all
// handled. handle does that and says false when the server stops. It returns
// once the queue is what holds the next event.
func (d *dispatcher) catchUpOwner(ctx context.Context, owner kernel.OwnerID, handle func(context.Context, eventlogdomain.Event) bool) {
	for {
		m, ok := d.stillMissed(owner)
		if !ok {
			return
		}
		if d.s.events == nil {
			d.caughtUp(owner, m.upTo)
			continue
		}
		evs, err := d.s.events.ListEvents(ctx, owner, m.after, catchUpPage)
		if err != nil {
			d.s.log.WarnContext(ctx, "notification catch-up failed; retrying", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		next := m.upTo // nothing left in the log up to there
		for _, e := range evs {
			if e.Seq > m.upTo {
				break
			}
			if ctx.Err() != nil {
				return
			}
			if !handle(ctx, e) {
				return
			}
		}
		if n := len(evs); n == catchUpPage {
			next = min(next, evs[n-1].Seq)
		}
		d.caughtUp(owner, next)
	}
}

func (d *dispatcher) stillMissed(owner kernel.OwnerID) (missed, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	m, ok := d.missed[owner]
	return m, ok
}

// caughtUp notes that everything up to seq was handled. It takes the lock
// route takes, so an event is either in the stretch or in the queue.
func (d *dispatcher) caughtUp(owner kernel.OwnerID, seq int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	m := d.missed[owner]
	if seq >= m.upTo {
		delete(d.missed, owner)
		return
	}
	m.after = seq
	d.missed[owner] = m
}

// handle handles one event within HandleTimeout.
func (d *dispatcher) handle(ctx context.Context, e eventlogdomain.Event) {
	ctx, finish := tracework.Delivery(ctx, "notify", e.Seq)
	defer finish()
	// ClaimEvent precedes the send. Once started, finish within the regular
	// limit rather than leaving a claimed event unsent on shutdown.
	hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), HandleTimeout)
	defer cancel()
	if err := d.s.Handle(hctx, e); err != nil {
		d.s.log.WarnContext(ctx, "notification handling failed", "event", e.Seq, "kind", e.Kind, "error", err)
	}
}
