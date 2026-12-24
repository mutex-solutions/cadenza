package httpapi

import (
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const limitWindow = time.Minute

// limiter is a fixed-window counter per key, for unauthenticated calls
// (login, setup, pairing). One process, one owner: memory is enough.
type limiter struct {
	mu     sync.Mutex
	clock  kernel.Clock
	counts map[string]window
	swept  time.Time
}

type window struct {
	start time.Time
	n     int
}

func newLimiter(c kernel.Clock) *limiter { return &limiter{clock: c, counts: map[string]window{}} }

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
	// Drop finished windows, at most once per window: a caller with ever new
	// addresses must not make every other call walk the whole table.
	if len(l.counts) > 10000 && now.Sub(l.swept) >= limitWindow {
		l.swept = now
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

// refund gives back one try counted for key in its current window.
func (l *limiter) refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if w, ok := l.counts[key]; ok && w.n > 0 && l.clock.Now().Sub(w.start) < limitWindow {
		w.n--
		l.counts[key] = w
	}
}

// left is how long until key's window starts afresh.
func (l *limiter) left(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return max(l.counts[key].start.Add(limitWindow).Sub(l.clock.Now()), 0)
}
