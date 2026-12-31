package pace

import (
	"runtime"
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
	return growth(3, parts, part, whole)
}

// SerialGrowth measures Growth for work that runs on one processor. Process
// time also counts the garbage collector, so keep its workers on that processor.
func SerialGrowth(rounds, parts int, part, whole func()) float64 {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	return growth(rounds, parts, part, whole)
}

// long is how much one side has to take at least. Some clocks move only every
// half a millisecond or more: they show nothing of work that is shorter.
const long = 20 * time.Millisecond

// A pause can only add time. Take the fastest round for each size separately.
func growth(rounds, parts int, part, whole func()) float64 {
	repeats := 1
	for repeats < 1<<10 && taken(repeats*parts, part) < long {
		repeats *= 2
	}
	inParts, atOnce := time.Duration(1<<62), time.Duration(1<<62)
	for range rounds {
		inParts = min(inParts, taken(repeats*parts, part))
		atOnce = min(atOnce, taken(repeats, whole))
	}
	return float64(atOnce) / float64(max(inParts, 1))
}

func taken(times int, work func()) time.Duration {
	start := used()
	for range times {
		work()
	}
	return used() - start
}
