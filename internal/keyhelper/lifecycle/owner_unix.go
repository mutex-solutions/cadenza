//go:build unix

package lifecycle

import (
	"io/fs"
	"syscall"
)

// owner is who a file belongs to; false when the system doesn't say.
func owner(about fs.FileInfo) (uid uint32, known bool) {
	s, ok := about.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return s.Uid, true
}
