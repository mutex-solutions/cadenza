package sqlite

import (
	"os"

	"golang.org/x/sys/unix"
)

// madeAt is when the file was made, in nanoseconds; 0 when the file system
// doesn't say.
func madeAt(path string, _ os.FileInfo) int64 {
	var st unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_BTIME, &st); err != nil || st.Mask&unix.STATX_BTIME == 0 {
		return 0
	}
	return st.Btime.Sec*1e9 + int64(st.Btime.Nsec)
}
