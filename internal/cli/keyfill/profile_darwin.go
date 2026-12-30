package keyfill

import (
	"os"

	"golang.org/x/sys/unix"
)

// holdFlags are for a handle on a file or link itself. macOS has no O_PATH:
// O_EVTONLY only watches, and O_SYMLINK opens a link instead of following it.
const holdFlags = unix.O_EVTONLY | unix.O_SYMLINK | unix.O_NONBLOCK

// enterFolder is openFolder for a folder whose rights may be missing.
func enterFolder(in *os.File, name string) (*os.File, made, error) {
	_ = unix.Fchmodat(fd(in), name, 0o700, unix.AT_SYMLINK_NOFOLLOW)
	return openFolder(in, name)
}
