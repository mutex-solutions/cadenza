//go:build unix

package diskfull

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

// Is reports whether err is the system's own word for a full disk or a used-up
// quota.
func Is(err error) bool { return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) }

// Under reports whether the file system of dir has less than room bytes left,
// or no place for another file. It says no when it can't tell.
func Under(dir string, room uint64) bool {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return false
	}
	// A file system that doesn't count its files says 0 of 0.
	return st.Bavail*uint64(st.Bsize) < room || st.Files > 0 && st.Ffree == 0 //nolint:gosec // the block size is positive
}
