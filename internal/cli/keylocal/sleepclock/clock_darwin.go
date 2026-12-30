package sleepclock

import (
	"encoding/binary"
	"syscall"
	"time"
)

// sinceStart is the time of day less the time the computer started, as the
// system's own CLOCK_MONOTONIC has it: setting the clock moves both. A start
// that moved between the two readings is read again.
func sinceStart() time.Duration {
	for range 10 {
		before, ok := started()
		now := time.Now().Round(0)
		after, still := started()
		if !ok || !still {
			return unreadable
		}
		if before.Equal(after) {
			return now.Sub(before)
		}
	}
	return unreadable
}

func started() (time.Time, bool) {
	raw, err := syscall.Sysctl("kern.boottime")
	if err != nil || len(raw) < 12 {
		return time.Time{}, false
	}
	// A timeval: 8 bytes of seconds, 4 of microseconds, then padding.
	seconds := binary.LittleEndian.Uint64([]byte(raw[:8]))
	micros := binary.LittleEndian.Uint32([]byte(raw[8:12]))
	return time.Unix(int64(seconds), int64(micros)*1000), true //nolint:gosec // G115: the system's own numbers
}
