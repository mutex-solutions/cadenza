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

// fail counts a failed sign-in for key. A full table drops expired
// failures and then the oldest, so a flood of keys cannot make new
// backoffs fail open.
func (a *attempts) fail(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock.Now()
	if _, exists := a.failed[key]; !exists && len(a.failed) >= maxTracked {
		for k, f := range a.failed {
			if now.Sub(f.last) >= 2*maxBackoff {
				delete(a.failed, k)
			}
		}
		if len(a.failed) >= maxTracked {
			a.evictOldestFailedLocked()
		}
	}
	f := a.failed[key]
	if now.Sub(f.last) >= 2*maxBackoff {
		f.n = 0
	}
	f.n++
	f.last = now
	a.failed[key] = f
}

func (a *attempts) evictOldestFailedLocked() {
	var oldestKey string
	var oldest time.Time
	first := true
	for k, f := range a.failed {
		if first || f.last.Before(oldest) || (f.last.Equal(oldest) && k < oldestKey) {
			oldestKey, oldest, first = k, f.last, false
		}
	}
	if !first {
		delete(a.failed, oldestKey)
	}
}

// waiting is how long key must still wait before its next try; 0 when it
// may try now.
func (a *attempts) waiting(key string) time.Duration {
	return a.waitingAfter(key, backoffAfter)
}

func (a *attempts) waitingAfter(key string, backoff func(int) time.Duration) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	f, ok := a.failed[key]
	if !ok {
		return 0
	}
	return max(f.last.Add(backoff(f.n)).Sub(a.clock.Now()), 0)
}

// clear forgets key's failures after a success.
func (a *attempts) clear(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failed, key)
}
