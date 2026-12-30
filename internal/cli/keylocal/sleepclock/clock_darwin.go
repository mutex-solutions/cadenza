package sleepclock

import (
	"time"

	"golang.org/x/sys/unix"
)

// sinceStart reads CLOCK_MONOTONIC_RAW, the system's mach_continuous_time: it
// goes on while the computer sleeps, and nobody can set it. CLOCK_MONOTONIC is
// the time of day less kern.boottime instead, which a sandbox may not read.
func sinceStart() time.Duration {
	var t unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &t) != nil {
		return Unreadable
	}
	return time.Duration(t.Nano())
}
