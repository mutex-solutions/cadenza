package sharing

import (
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// hourly lets each account do something a number of times an hour. It is kept
// in memory only (one server process per database): a restart starts anew.
type hourly struct {
	clock kernel.Clock
	limit int
	mu    sync.Mutex
	seen  map[kernel.OwnerID]hour
}

type hour struct {
	start time.Time
	n     int
}

func newHourly(clock kernel.Clock, limit int) *hourly {
	return &hourly{clock: clock, limit: limit, seen: map[kernel.OwnerID]hour{}}
}

// take counts one try and refuses the one past the limit. Taking first and
// giving a good one back keeps a burst from passing all at once.
func (h *hourly) take(owner kernel.OwnerID) *kernel.Error { return h.takeUpTo(owner, h.limit) }

func (h *hourly) takeUpTo(owner kernel.OwnerID, limit int) *kernel.Error {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	w, ok := h.seen[owner]
	if !ok || now.Sub(w.start) >= time.Hour {
		h.forget(now)
		w = hour{start: now}
	}
	if w.n >= limit {
		return kernel.RateLimited(w.start.Add(time.Hour).Sub(now))
	}
	w.n++
	h.seen[owner] = w
	return nil
}

// giveBack uncounts a try that turned out right.
func (h *hourly) giveBack(owner kernel.OwnerID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w, ok := h.seen[owner]; ok && w.n > 0 {
		w.n--
		h.seen[owner] = w
	}
}

// spent are the accounts that have to wait now.
func (h *hourly) spent() []kernel.OwnerID {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.forget(h.clock.Now())
	var out []kernel.OwnerID
	for owner, w := range h.seen {
		if w.n >= h.limit {
			out = append(out, owner)
		}
	}
	return out
}

// forget drops the hours that are over. The caller holds mu.
func (h *hourly) forget(now time.Time) {
	for owner, w := range h.seen {
		if now.Sub(w.start) >= time.Hour {
			delete(h.seen, owner)
		}
	}
}
