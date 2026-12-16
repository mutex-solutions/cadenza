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
}

type window struct {
	start time.Time
	n     int
}

func newAttempts(clock kernel.Clock) *attempts {
	return &attempts{clock: clock, seen: map[string]window{}, failed: map[string]failure{}}
}

// over reports whether key has reached limit in the current window.
func (a *attempts) over(key string, limit int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := a.current(key)
	return w.n >= limit
}

// add counts one event for key.
func (a *attempts) add(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.seen) >= maxTracked {
		a.dropExpired()
	}
	w := a.current(key)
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

// current is key's window, restarted if it ran out. Callers hold mu.
func (a *attempts) current(key string) window {
	now := a.clock.Now()
	w, ok := a.seen[key]
	if !ok || now.Sub(w.start) >= attemptWindow {
		return window{start: now}
	}
	return w
}

// errSlowDown is the answer once an account's attempts ran out. It reads the
// same whether or not the account exists.
func errSlowDown() error {
	return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many attempts", Fix: "wait a little and try again"}
}
