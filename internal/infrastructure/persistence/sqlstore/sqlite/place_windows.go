package sqlite

import (
	"os"
	"syscall"
)

// numberOf is 0: Windows gives a file's number only for an open file. The
// time it was made tells a copy apart.
func numberOf(os.FileInfo) uint64 { return 0 }

// madeAt is when the file was made, in nanoseconds.
func madeAt(_ string, info os.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return st.CreationTime.Nanoseconds()
	}
	return 0
}
