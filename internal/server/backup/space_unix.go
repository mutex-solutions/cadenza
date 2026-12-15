//go:build unix

package backup

import "golang.org/x/sys/unix"

// freeBytes is the space available to this user in dir's file system.
func freeBytes(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil //nolint:gosec // the block size is positive
}
