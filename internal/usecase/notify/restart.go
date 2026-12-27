// Only the position in the event log needs to survive a stop. Claims already
// keep a second pass over another account's completed work from sending twice.

package notify

import (
	"context"
	"strconv"
	"time"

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
			return d.settings.SetSetting(ctx, positionKey, strconv.FormatInt(from, 10))
		}
		if err != nil {
			return err
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return kernel.Invalid("invalid notification position")
		}
		after = min(n, from)
		return nil
	})
	return after, ok
}

// rememberPost keeps the restart cursor before any unclaimed delayed post.
func (d *dispatcher) rememberPost(seq int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rewind == 0 || seq < d.rewind {
		d.rewind = seq
	}
}

// savePosition runs after all workers have stopped. Never pass the first
// event waiting in any queue, including work that didn't fit in memory.
func (d *dispatcher) savePosition(ctx context.Context, after int64) {
	if d.settings == nil {
		return
	}
	if d.rewind > 0 {
		after = min(after, d.rewind-1)
	}
	for _, q := range d.queues {
		if len(q) > 0 {
			after = min(after, (<-q).Seq-1)
		}
	}
	for _, m := range d.missed {
		after = min(after, m.after)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := d.settings.SetSetting(ctx, positionKey, strconv.FormatInt(after, 10)); err != nil {
		d.s.log.Warn("saving the notification position failed", "error", err)
	}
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
