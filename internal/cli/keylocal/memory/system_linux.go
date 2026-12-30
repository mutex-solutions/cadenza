package memory

import (
	"fmt"
	"syscall"
)

// dontDump is MADV_DONTDUMP, which syscall lacks on some processors.
const dontDump = 16

// undumpable is needed beside the limit, which a system that hands core files
// to a program ignores. It also shuts the memory to other programs of the
// helper's own user.
func undumpable() error { return setDumpable(0) }

func setDumpable(to uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, to, 0); errno != 0 {
		return fmt.Errorf("set whether the process is dumpable: %w", errno)
	}
	return nil
}

// leaveOut keeps pages out of a core file that is made all the same.
func leaveOut(page []byte) error {
	return syscall.Madvise(page, dontDump)
}

// drop frees the memory behind unlocked pages; their address stays taken.
func drop(page []byte) {
	_ = syscall.Madvise(page, syscall.MADV_DONTNEED)
}
