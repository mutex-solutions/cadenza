package harness

import (
	"runtime"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
)

// Settling limits: after load, goroutines may stay a few above the baseline
// (timers, the runtime) and the database pool may keep its idle connections.
const (
	settleTimeout  = 15 * time.Second
	settlePoll     = 100 * time.Millisecond
	goroutineSlack = 5
	// idleConnsAllowed is the largest idle pool of either engine (Postgres's 4)
	// plus the connection that holds the writer claim for as long as it runs.
	idleConnsAllowed = 5
)

// counts is a snapshot of what must return to normal after load.
type counts struct {
	goroutines int
	conns      int64
}

func snapshot(c *Client, counter *sqlcount.Counter) counts {
	c.CloseIdle()
	return counts{goroutines: runtime.NumGoroutine(), conns: counter.OpenConns()}
}

// settled reports whether now is back to normal compared with base.
func settled(base, now counts) bool {
	return now.goroutines <= base.goroutines+goroutineSlack && now.conns <= max(base.conns, idleConnsAllowed)
}

// settle waits until goroutines and connections are back to normal, or the
// timeout passes, and returns the last snapshot.
func settle(c *Client, counter *sqlcount.Counter, base counts) (counts, bool) {
	deadline := time.Now().Add(settleTimeout)
	for {
		now := snapshot(c, counter)
		if settled(base, now) {
			return now, true
		}
		if time.Now().After(deadline) {
			return now, false
		}
		time.Sleep(settlePoll)
	}
}

// heapMB is the live heap after a full collection.
func heapMB() float64 {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return float64(ms.HeapAlloc) / (1 << 20)
}
