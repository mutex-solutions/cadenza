package harness

import "syscall"

// memoryDir is a folder kept in memory, or "" when there is none with room.
func memoryDir() string {
	const dir, room = "/dev/shm", 1 << 30
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil || st.Bavail*uint64(st.Bsize) < room { //nolint:gosec // a block size is positive
		return ""
	}
	return dir
}
