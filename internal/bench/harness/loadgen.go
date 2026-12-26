package harness

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

const (
	tick        = time.Millisecond
	maxInFlight = 2048 // more requests than this waiting means overload; the rest are dropped
)

// openLoop sends requests from mix at a fixed rate whatever the server's
// speed, as independent agents and readers do. Latency is measured from when
// a request was due, not when it was sent, so a stalled server cannot hide
// its delay (no coordinated omission).
type openLoop struct {
	w        *World
	mix      []Action
	cum      []float64 // cumulative weights of mix
	room     int       // the most requests in flight; further ones are dropped
	done     atomic.Int64
	inFlight atomic.Int64

	mu       sync.Mutex
	times    map[string][]time.Duration
	errors   int
	firstErr error
	dropped  int
	// gap is the longest the generator itself went without running: a
	// stall that long is the machine's, not the server's.
	gap time.Duration
}

func newOpenLoop(w *World, mix []Action) *openLoop {
	l := &openLoop{w: w, mix: mix, room: maxInFlight, times: map[string][]time.Duration{}}
	total := 0.0
	for _, a := range mix {
		total += a.Rate
		l.cum = append(l.cum, total)
	}
	return l
}

// pick chooses the k-th request's action by its share of the mix, spreading
// each action evenly through time (a low-discrepancy sequence, so runs are
// repeatable).
func (l *openLoop) pick(k int) Action {
	u := math.Mod(float64(k)*0.6180339887498949, 1) * l.cum[len(l.cum)-1]
	for i, c := range l.cum {
		if u < c {
			return l.mix[i]
		}
	}
	return l.mix[len(l.mix)-1]
}

// run sends rate requests per second until d passes or ctx ends, then waits
// for the requests in flight. It returns how many were scheduled and the
// time it ran.
func (l *openLoop) run(ctx context.Context, rate float64, d time.Duration) (int, time.Duration) {
	began := time.Now()
	sem := make(chan struct{}, l.room)
	var wg sync.WaitGroup
	t := time.NewTicker(tick)
	defer t.Stop()
	sent := 0
	last := time.Duration(0)
	for ctx.Err() == nil {
		elapsed := time.Since(began)
		l.gap = max(l.gap, elapsed-last)
		last = elapsed
		// Even a late final tick owes the calls due before the step ended.
		for due := dueBy(min(elapsed, d-time.Nanosecond), rate); sent < due; sent++ {
			at := began.Add(dueAt(sent, rate))
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go l.send(ctx, &wg, sem, sent, at)
			default:
				l.record("", 0, errDropped)
			}
		}
		if elapsed >= d {
			break
		}
		select {
		case <-ctx.Done():
		case <-t.C:
		}
	}
	elapsed := time.Since(began)
	wg.Wait()
	return sent, elapsed
}

// Request zero is due at the start of the step, then one per interval.
func dueAt(k int, rate float64) time.Duration {
	return time.Duration(float64(k) / rate * float64(time.Second))
}

// dueBy counts requests due at or before elapsed.
func dueBy(elapsed time.Duration, rate float64) int {
	if elapsed < 0 || rate <= 0 {
		return 0
	}
	return 1 + int(elapsed.Seconds()*rate)
}

func (l *openLoop) send(ctx context.Context, wg *sync.WaitGroup, sem chan struct{}, k int, due time.Time) {
	defer wg.Done()
	defer func() { <-sem }()
	l.inFlight.Add(1)
	defer l.inFlight.Add(-1)
	a := l.pick(k)
	var err error
	if a.Measure != nil {
		_, err = a.Measure(ctx, l.w, k)
	} else {
		_, err = l.w.c.Do(ctx, a.background(l.w, k), nil)
	}
	took := time.Since(due)
	if err == nil && a.Measure == nil {
		err = l.w.takeBack(ctx, takeBackAt) // not timed
	}
	if ctx.Err() != nil {
		return // stopped mid-request; not the server's doing
	}
	l.record(a.Name, took, err)
}

// errDropped is a request never sent because too many were in flight.
var errDropped = errors.New("dropped: too many requests in flight")

func (l *openLoop) record(name string, took time.Duration, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case errors.Is(err, errDropped):
		l.dropped++
	case err != nil:
		l.errors++
		if l.firstErr == nil {
			l.firstErr = err
		}
	default:
		l.times[name] = append(l.times[name], took)
	}
	l.done.Add(1)
}

func (l *openLoop) summary() (map[string]stats.Summary, stats.Summary) {
	l.mu.Lock()
	defer l.mu.Unlock()
	per := map[string]stats.Summary{}
	var all []time.Duration
	for name, ts := range l.times {
		per[name] = stats.Summarize(ts)
		all = append(all, ts...)
	}
	return per, stats.Summarize(all)
}

func (l *openLoop) counts() (done, errors, dropped int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return int(l.done.Load()), l.errors, l.dropped
}

func mix(actions []Action) []Action {
	var out []Action
	for _, a := range actions {
		if a.Rate > 0 && a.Call != nil {
			out = append(out, a)
		}
	}
	return out
}
