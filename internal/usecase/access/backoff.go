package access

import (
	"time"
)

// Sign-in failures slow down, never lock out: the first few are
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
// failures, then the key with the fewest: a flood of keys that fail once
// each churns among itself, can't make new backoffs fail open and can't end
// the wait of a key that failed often.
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
			a.evictFewestFailedLocked()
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

// evictFewestFailedLocked forgets the key with the fewest failures, the
// oldest of those.
func (a *attempts) evictFewestFailedLocked() {
	var key string
	var fewest failure
	first := true
	for k, f := range a.failed {
		if first || f.n < fewest.n || (f.n == fewest.n && (f.last.Before(fewest.last) || (f.last.Equal(fewest.last) && k < key))) {
			key, fewest, first = k, f, false
		}
	}
	if !first {
		delete(a.failed, key)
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

func (a *attempts) clear(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failed, key)
}
