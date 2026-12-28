//go:build unix

package cli

import (
	"io/fs"
	"os"
	"syscall"
)

// onlyOurs is whether the folder is this user's and nobody else can write to
// it.
func onlyOurs(i fs.FileInfo) bool {
	st, ok := i.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid() && i.Mode().Perm()&0o022 == 0
}
