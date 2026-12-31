package pace

import (
	"runtime"
	"runtime/debug"
	"time"
)

// Growth is how many times more a whole piece of work costs than its parts
// done one by one: about 1 when the cost is in proportion to the size, about
// parts when it grows with the square. part does one of the equal parts.
//
// It counts the processor time of this process, not the time that passes, so
// other programs that keep the machine busy don't add to it. The two sides
// do the same amount of work and take turns, so what does change with the
// machine (its clock, its caches) changes for both. Nothing else of the
// process may run meanwhile: not for tests with t.Parallel.
func Growth(parts int, part, whole func()) float64 {
	return growth(processorTime, 3, parts, part, whole)
}

// SerialGrowth measures Growth for work of the calling goroutine alone. It
// counts the instructions this takes, where the system lets a program count its
// own. Time also has in it how long memory takes to answer: a small text stays
// in the processor's cache and a big one doesn't, and while other programs use
// the memory too, each character of the big one can take over twice as long.
// Elsewhere it is processor time.
//
// The garbage collector rests meanwhile: it goes through all that is in use,
// again and again, which is more within the whole than within a part.
func SerialGrowth(rounds, parts int, part, whole func()) float64 {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	runtime.LockOSThread() // the counter is this thread's
	defer runtime.UnlockOSThread()
	if c := openCounter(); c != nil {
		defer c.close()
		g := growth(meter{c.read, 10_000_000}, rounds, parts, part, whole)
		if c.complete() {
			return g
		}
	}
	return growth(processorTime, rounds, parts, part, whole)
}

// meter is what work is measured with. long is how much one side has to take
// at least, so that what the meter doesn't show is little beside it.
type meter struct {
	used func() int64
	long int64
}

// Some clocks move only every half a millisecond or more: they show nothing of
// work that is shorter.
var processorTime = meter{func() int64 { return int64(used()) }, int64(20 * time.Millisecond)}

// A pause can only add. Take the least round for each size separately.
func growth(m meter, rounds, parts int, part, whole func()) float64 {
	repeats := 1
	for repeats < 1<<10 && m.taken(repeats*parts, part) < m.long {
		repeats *= 2
	}
	inParts, atOnce := int64(1<<62), int64(1<<62)
	for range rounds {
		inParts = min(inParts, m.taken(repeats*parts, part))
		atOnce = min(atOnce, m.taken(repeats, whole))
	}
	return float64(atOnce) / float64(max(inParts, 1))
}

func (m meter) taken(times int, work func()) int64 {
	runtime.GC() // what was left before is not this work's
	start := m.used()
	for range times {
		work()
	}
	return m.used() - start
}
