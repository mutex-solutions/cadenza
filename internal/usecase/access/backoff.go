package access

import (
	"time"
)

// Sign-in failures slow down, never lock out (R54, T5): the first few are
// free, then each one doubles the wait before the next try from the same
// address, up to maxBackoff. A success from that address starts afresh.
const (
	freeFailures = 3
	maxBackoff   = 10 * time.Minute
)

// failure is one key's run of failed sign-ins.
type failure struct {
	n    int
	last time.Time
}

// backoffAfter is how long to wait after n failures in a row.
func backoffAfter(n int) time.Duration {
	if n < freeFailures {
		return 0
	}
	shift := min(n-freeFailures, 20)
	return min(time.Second<<shift, maxBackoff)
}

// fail counts a failed sign-in for key.
func (a *attempts) fail(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.failed) >= maxTracked {
		a.failed = map[string]failure{}
	}
	now := a.clock.Now()
	f := a.failed[key]
	if now.Sub(f.last) >= 2*maxBackoff {
		f.n = 0
	}
	f.n++
	f.last = now
	a.failed[key] = f
}

// waiting reports whether key must still wait before its next try.
func (a *attempts) waiting(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	f, ok := a.failed[key]
	return ok && a.clock.Now().Before(f.last.Add(backoffAfter(f.n)))
}

// clear forgets key's failures after a success.
func (a *attempts) clear(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failed, key)
}
