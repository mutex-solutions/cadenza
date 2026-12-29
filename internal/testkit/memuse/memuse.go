// Package memuse measures what a call allocates, for tests that a large input
// costs little. It imports nothing of Cadenza, so every package can use it.
package memuse

import "runtime"

// Of is how many bytes run asks for, roughly: other goroutines count too.
func Of(run func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	run()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}
