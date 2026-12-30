package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

func keyOwner(fd int) bool {
	u, e := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	return e == nil && int(u.Uid) == os.Getuid()
}
