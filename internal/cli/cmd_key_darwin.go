package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

func keyOwner(fd int) bool {
	u, e := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	return e == nil && int(u.Uid) == os.Getuid()
}
