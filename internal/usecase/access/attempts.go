package access

import (
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Attempt limits per account (R54). Limits per address are the HTTP layer's;
// failed sign-ins back off instead (backoff.go).
const (
	emailsPerWindow = 3 // sign-in or verification emails to one address or account per window
	attemptWindow   = 10 * time.Minute
	maxTracked      = 10000 // keys kept before expired windows are dropped
)

// attempts counts events per key in fixed windows. When it tracks too many
// keys it drops the expired windows, so a flood of made-up keys can't grow it
// for long and can't wipe the counts of live ones; the HTTP layer's
// per-address limit stops floods first.
type attempts struct {
	mu     sync.Mutex
	clock  kernel.Clock
	seen   map[string]window
	failed map[string]failure
	known  map[string]time.Time
}

type window struct {
	start time.Time
	n     int
}

func newAttempts(clock kernel.Clock) *attempts {
	return &attempts{clock: clock, seen: map[string]window{}, failed: map[string]failure{}, known: map[string]time.Time{}}
}

// over reports whether key has reached limit in the current window.
func (a *attempts) over(key string, limit int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := a.current(key)
	return w.n >= limit
}

// add counts one event for key. When the table is full it drops expired
// windows and then the oldest, so a flood of keys cannot make new limits
// fail open.
func (a *attempts) add(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock.Now()
	if _, exists := a.seen[key]; !exists && len(a.seen) >= maxTracked {
		a.dropExpired()
		if len(a.seen) >= maxTracked {
			a.evictOldestSeenLocked()
		}
	}
	w := a.currentAt(now, key)
	w.n++
	a.seen[key] = w
}

// dropExpired forgets windows that ran out. Callers hold mu.
func (a *attempts) dropExpired() {
	now := a.clock.Now()
	for k, w := range a.seen {
		if now.Sub(w.start) >= attemptWindow {
			delete(a.seen, k)
		}
	}
}

func (a *attempts) evictOldestSeenLocked() {
	var oldestKey string
	var oldest time.Time
	first := true
	for k, w := range a.seen {
		if first || w.start.Before(oldest) || (w.start.Equal(oldest) && k < oldestKey) {
			oldestKey, oldest, first = k, w.start, false
		}
	}
	if !first {
		delete(a.seen, oldestKey)
	}
}

// markKnown remembers an address where the account signed in successfully;
// a password flood from elsewhere cannot lock that address out.
func (a *attempts) markKnown(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock.Now()
	if len(a.known) >= maxTracked {
		var oldestKey string
		var oldest time.Time
		first := true
		for k, t := range a.known {
			if first || t.Before(oldest) || (t.Equal(oldest) && k < oldestKey) {
				oldestKey, oldest, first = k, t, false
			}
		}
		if !first {
			delete(a.known, oldestKey)
		}
	}
	a.known[key] = now
}

func (a *attempts) isKnown(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.known[key]
	return ok
}

// current is key's window, restarted if it ran out. Callers hold mu.
func (a *attempts) current(key string) window {
	return a.currentAt(a.clock.Now(), key)
}

func (a *attempts) currentAt(now time.Time, key string) window {
	w, ok := a.seen[key]
	if !ok || now.Sub(w.start) >= attemptWindow {
		return window{start: now}
	}
	return w
}

// left is how long until key's current window ends; 0 when it has none.
func (a *attempts) left(key string) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock.Now()
	w := a.currentAt(now, key)
	if w.n == 0 {
		return 0
	}
	return w.start.Add(attemptWindow).Sub(now)
}

// errSlowDown is the answer once an account's attempts ran out, saying when
// to try again. It reads the same whether or not the account exists.
func errSlowDown(after time.Duration) error {
	return kernel.RateLimited(after)
}
