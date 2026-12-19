package httpapi

import (
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// limitWindow is the window every limit here counts in.
const limitWindow = time.Minute

// limiter is a fixed-window counter per key, for unauthenticated calls
// (login, setup, pairing). One process, one owner: memory is enough.
type limiter struct {
	mu     sync.Mutex
	clock  kernel.Clock
	counts map[string]window
}

type window struct {
	start time.Time
	n     int
}

func newLimiter(c kernel.Clock) *limiter { return &limiter{clock: c, counts: map[string]window{}} }

// under reports whether key has room for one more this window, without
// counting a try. Pair with allow when the try fails.
func (l *limiter) under(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	w := l.counts[key]
	if now.Sub(w.start) >= limitWindow {
		return true
	}
	return w.n < limit
}

func (l *limiter) allow(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	w := l.counts[key]
	if now.Sub(w.start) >= limitWindow {
		w = window{start: now}
	}
	w.n++
	l.counts[key] = w
	if len(l.counts) > 10000 { // keep memory bounded
		for k, v := range l.counts {
			if now.Sub(v.start) >= limitWindow {
				delete(l.counts, k)
			}
		}
	}
	return w.n <= limit
}

// check counts one try for key and, past limit, refuses it with the time
// left in key's window.
func (l *limiter) check(key string, limit int) error {
	if l.allow(key, limit) {
		return nil
	}
	return kernel.RateLimited(l.left(key))
}

// refuse is the answer for key once it is over its limit: the time left in
// its window.
func (l *limiter) refuse(key string) error { return kernel.RateLimited(l.left(key)) }

// left is how long until key's window starts afresh.
func (l *limiter) left(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return max(l.counts[key].start.Add(limitWindow).Sub(l.clock.Now()), 0)
}
