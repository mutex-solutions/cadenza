package access

import (
	"slices"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Attempt limits per account. Limits per address are the HTTP layer's;
// failed sign-ins back off instead (backoff.go).
const (
	emailsPerWindow = 3 // sign-in or verification emails to one address or account per window
	attemptWindow   = 10 * time.Minute
	maxTracked      = 10000 // keys kept at most; past it the oldest window goes
)

// attempts counts events per key in fixed windows, at most maxTracked of
// them: expired windows go first, then the oldest, so a flood of made-up keys
// can't grow it and can't wipe the counts of recent ones; the HTTP layer's
// per-address limit stops floods first.
type attempts struct {
	mu     sync.Mutex
	clock  kernel.Clock
	window time.Duration
	seen   map[string]window
	order  []stamp // every window, oldest first
	single []stamp // windows that counted one event, oldest first: evicted first
	failed map[string]failure
	known  map[string]time.Time
}

type window struct {
	start time.Time
	n     int
}

func newAttempts(clock kernel.Clock) *attempts { return newAttemptsPer(attemptWindow, clock) }

func newAttemptsPer(per time.Duration, clock kernel.Clock) *attempts {
	return &attempts{clock: clock, window: per, seen: map[string]window{}, failed: map[string]failure{}, known: map[string]time.Time{}}
}

// countIn counts one event for key and returns its window. Windows are kept in the order they started,
// so expired ones are dropped from the front and, when the table is full of
// live ones, the oldest window that counted a single event goes (then the
// oldest of all): a flood of made-up keys, one event each, churns among
// itself and leaves the counts of keys that are really being tried. Each call
// costs O(1) on average, never a scan of the whole table, and new keys are
// always counted, so a flood cannot make new limits fail open.
// Callers hold mu.
func (a *attempts) countIn(key string) window {
	now := a.clock.Now()
	a.dropExpired(now)
	_, exists := a.seen[key]
	if !exists && len(a.seen) >= maxTracked {
		a.evictOldest()
	}
	w := a.currentAt(now, key)
	// A window whose events were all given back has its stamps already.
	if !exists {
		st := stamp{key: key, start: w.start}
		a.order = append(a.order, st)
		a.single = append(a.single, st)
	}
	w.n++
	a.seen[key] = w
	// Stale stamps are skipped when they reach the front; compacting once
	// the lists hold twice the table keeps them bounded at O(1) per add.
	if len(a.order) > 2*maxTracked {
		a.order = slices.DeleteFunc(a.order, a.stale)
	}
	if len(a.single) > 2*maxTracked {
		a.single = slices.DeleteFunc(a.single, a.notSingle)
	}
	return w
}

// take counts one event for key and reports whether it is within limit; one
// past the limit is refused and not counted. Checking and counting at once is
// what stops a burst of requests from all passing the check. refund gives the
// event back, for a try that turned out right.
func (a *attempts) take(key string, limit int) (refund func(), ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current(key).n >= limit {
		return nil, false
	}
	start := a.countIn(key).start
	return func() { a.giveBack(stamp{key: key, start: start}) }, true
}

// giveBack takes one event off the window it was counted in. Once that window
// is over there is nothing to give back: a newer one counts other events.
func (a *attempts) giveBack(s stamp) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if w := a.seen[s.key]; !a.stale(s) && w.n > 0 {
		w.n--
		a.seen[s.key] = w
	}
}

// stamp is when a key's window started; order lists them oldest first.
// A stamp whose key has since started a new window, or was dropped, is
// stale and skipped.
type stamp struct {
	key   string
	start time.Time
}

func (a *attempts) stale(s stamp) bool {
	w, ok := a.seen[s.key]
	return !ok || !w.start.Equal(s.start)
}

// notSingle reports whether a single stamp no longer names a live window
// that counted one event.
func (a *attempts) notSingle(s stamp) bool {
	return a.stale(s) || a.seen[s.key].n != 1
}

// dropExpired forgets windows that ran out, from the oldest, and the
// single stamps that no longer apply. Callers hold mu.
func (a *attempts) dropExpired(now time.Time) {
	for len(a.order) > 0 {
		s := a.order[0]
		if !a.stale(s) {
			if now.Sub(s.start) < a.window {
				break
			}
			delete(a.seen, s.key)
		}
		a.order = a.order[1:]
	}
	for len(a.single) > 0 && a.notSingle(a.single[0]) {
		a.single = a.single[1:]
	}
}

// evictOldest forgets the oldest live window that counted one event, or
// else the oldest live window. Callers hold mu.
func (a *attempts) evictOldest() {
	for len(a.single) > 0 {
		s := a.single[0]
		a.single = a.single[1:]
		if !a.notSingle(s) {
			delete(a.seen, s.key)
			return
		}
	}
	for len(a.order) > 0 {
		s := a.order[0]
		a.order = a.order[1:]
		if !a.stale(s) {
			delete(a.seen, s.key)
			return
		}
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
	if !ok || now.Sub(w.start) >= a.window {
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
	return w.start.Add(a.window).Sub(now)
}

// errSlowDown is the answer once an account's attempts ran out, saying when
// to try again. It reads the same whether or not the account exists.
func errSlowDown(after time.Duration) error {
	return kernel.RateLimited(after)
}
