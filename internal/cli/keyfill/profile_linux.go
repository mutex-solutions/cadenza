package keyfill

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// holdFlags are for a handle on a file or link itself. It opens nothing for
// reading, so that a pipe or a missing right doesn't matter.
const holdFlags = unix.O_PATH | unix.O_NOFOLLOW

// enterFolder is openFolder for a folder whose rights may be missing, and that
// may have something mounted on it: then it is an error.
func enterFolder(in *os.File, name string) (*os.File, made, error) {
	n, err := unix.Openat2(fd(in), name, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
	switch err {
	case nil:
	case unix.ENOSYS, unix.EPERM: // an old kernel, or a sandbox that doesn't know the call
		return openFolder(in, name)
	default:
		return nil, made{}, err
	}
	place := os.NewFile(uintptr(n), name)
	defer place.Close()
	// Through the descriptor, for the name may lead elsewhere by now.
	_ = os.Chmod("/proc/self/fd/"+strconv.Itoa(n), 0o700) //nolint:gosec // its owner needs all three to empty it
	return openFolder(place, ".")
}
