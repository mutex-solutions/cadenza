// Only the position in the event log needs to survive a stop. Claims already
// keep a second pass over another account's completed work from sending twice.
// It is saved each minute too, when it changed: a server that ends without a
// stop then leaves little to go through again, so an event that notified
// nobody isn't judged a second time by what holds an hour later.

package notify

import (
	"context"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const positionKey = "notifications_after"

func (d *dispatcher) resume(ctx context.Context, from int64) (int64, bool) {
	if d.settings == nil {
		return from, true
	}
	after := from
	ok := d.retry(ctx, func() error {
		value, err := d.settings.GetSetting(ctx, positionKey)
		if kernel.Is(err, kernel.KindNotFound) {
			// A first start has no backlog. Save its starting point for an unexpected stop.
			d.saved = from
			return d.settings.SetSetting(ctx, positionKey, strconv.FormatInt(from, 10))
		}
		if err != nil {
			return err
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return kernel.Invalid("invalid notification position")
		}
		after, d.saved = min(n, from), n
		return nil
	})
	return after, ok
}

// handled notes that e is done with, so the position may pass it.
func (d *dispatcher) handled(e eventlogdomain.Event) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.waiting, e.Seq)
}

// position is how far everything is handled when the events up to after were
// handed out: before the first one that waits, in a queue, for its turn or
// for room.
func (d *dispatcher) position(after int64) int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	for seq := range d.waiting {
		after = min(after, seq-1)
	}
	for _, m := range d.missed {
		after = min(after, m.after)
	}
	return after
}

// savePosition stores the position when it changed. Only follow calls it, so
// no event is being handed out meanwhile.
func (d *dispatcher) savePosition(ctx context.Context, after int64) {
	if d.settings == nil {
		return
	}
	after = d.position(after)
	if after == d.saved {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := d.settings.SetSetting(ctx, positionKey, strconv.FormatInt(after, 10)); err != nil {
		d.s.log.Warn("saving the notification position failed", "error", err)
		return
	}
	d.saved = after
}

func (d *dispatcher) retry(ctx context.Context, read func() error) bool {
	for ctx.Err() == nil {
		err := read()
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		d.s.log.Warn("notification catch-up failed; retrying", "error", err)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	return false
}
