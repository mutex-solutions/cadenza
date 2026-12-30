package sharing

import (
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// accountWindow counts each account's tries over a fixed time. It is kept
// in memory only (one server process per database): a restart starts anew.
type accountWindow struct {
	clock  kernel.Clock
	limit  int
	period time.Duration
	mu     sync.Mutex
	seen   map[kernel.OwnerID]tries
}

type tries struct {
	start     time.Time
	n, agents int
}

func newHourly(clock kernel.Clock, limit int) *accountWindow {
	return newAccountWindow(clock, limit, time.Hour)
}

func newAccountWindow(clock kernel.Clock, limit int, period time.Duration) *accountWindow {
	return &accountWindow{clock: clock, period: period, limit: limit, seen: map[kernel.OwnerID]tries{}}
}

// take counts one try and refuses the one past the limit. Taking first and
// giving a good one back keeps a burst from passing all at once.
func (h *accountWindow) take(owner kernel.OwnerID) *kernel.Error { return h.takeUpTo(owner, h.limit) }

func (h *accountWindow) takeUpTo(owner kernel.OwnerID, limit int) *kernel.Error {
	return h.takeFor(owner, limit, false)
}

func (h *accountWindow) takeFor(owner kernel.OwnerID, limit int, agent bool) *kernel.Error {
	const agentAsksPerMinute = 40
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	w, ok := h.seen[owner]
	if !ok || now.Sub(w.start) >= h.period {
		h.forget(now)
		w = tries{start: now}
	}
	if w.n >= limit || agent && w.agents >= agentAsksPerMinute {
		return kernel.RateLimited(w.start.Add(h.period).Sub(now))
	}
	if agent {
		w.agents++
	}
	w.n++
	h.seen[owner] = w
	return nil
}

// giveBack uncounts a try that turned out right.
func (h *accountWindow) giveBack(owner kernel.OwnerID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w, ok := h.seen[owner]; ok && w.n > 0 {
		w.n--
		h.seen[owner] = w
	}
}

// spent are the accounts that have to wait now.
func (h *accountWindow) spent() []kernel.OwnerID {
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

// forget drops the windows that are over. The caller holds mu.
func (h *accountWindow) forget(now time.Time) {
	for owner, w := range h.seen {
		if now.Sub(w.start) >= h.period {
			delete(h.seen, owner)
		}
	}
}
