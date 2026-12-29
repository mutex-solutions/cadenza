//go:build unix

package selfupdate

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// ownFile reports whether the file belongs to this user.
func ownFile(_ string, info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

// processEnded reports whether there is surely no process pid, whoever
// started it.
func processEnded(pid int) bool {
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
