package memdir

import "syscall"

// inMemory is a folder kept in memory, or "" when there is none with room that
// this user may write to.
func inMemory() string {
	if dir := "/dev/shm"; usable(dir) {
		return dir
	}
	return ""
}

func usable(dir string) bool {
	const room, writeAndEnter = 1 << 30, 0o3
	var st syscall.Statfs_t
	return syscall.Access(dir, writeAndEnter) == nil && syscall.Statfs(dir, &st) == nil &&
		st.Bavail*uint64(st.Bsize) >= room //nolint:gosec // a block size is positive
}
