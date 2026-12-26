//go:build unix

package sqlite

import (
	"os"
	"syscall"
)

// numberOf is the file's number on the disk.
func numberOf(info os.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 0
}
