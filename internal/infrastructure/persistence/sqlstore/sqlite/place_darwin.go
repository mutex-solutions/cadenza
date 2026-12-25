package sqlite

import (
	"os"
	"syscall"
)

// madeAt is when the file was made, in nanoseconds.
func madeAt(_ string, info os.FileInfo) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return st.Birthtimespec.Nano()
}
