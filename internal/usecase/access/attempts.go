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
	maxTracked      = 10000 // keys kept before the oldest window is dropped
)

// attempts counts events per key in fixed windows. It forgets everything
// when it tracks too many keys, so a flood of made-up emails can't grow it
// without bound; the HTTP layer's per-address limit stops floods first.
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
		a.seen = map[string]window{}
	}
	w := a.current(key)
	w.n++
	a.seen[key] = w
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
