package sleepclock

import (
	"syscall"
	"time"
	"unsafe"
)

// bootTime is CLOCK_BOOTTIME: it counts sleep, and nobody can set it.
const bootTime = 7

func sinceStart() time.Duration {
	var t syscall.Timespec
	// The standard library has no call for this clock.
	if _, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, bootTime, uintptr(unsafe.Pointer(&t)), 0); errno != 0 {
		return unreadable
	}
	return time.Duration(t.Nano())
}
