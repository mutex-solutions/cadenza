//go:build unix

package pace

import (
	"syscall"
	"time"
)

// used is the processor time this process has taken so far.
func used() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		panic(err) // only for a wrong argument
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
