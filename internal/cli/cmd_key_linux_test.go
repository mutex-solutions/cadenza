package cli

import "golang.org/x/sys/unix"

// readableByOthers reports whether programs of the same user may read this
// one's memory.
func readableByOthers() bool {
	mark, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	return err != nil || mark != 0
}
