package control

import (
	"fmt"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// handedOver is the socket launchd started this process with. The service's
// file asks for it the way inetd did it, as the standard input: the other way
// is a call of Apple's C library, and this program has no C in it.
func handedOver() (*os.File, error) {
	return os.NewFile(uintptr(syscall.Stdin), "control socket"), nil
}

// peerUser is the user who opened the connection, as the kernel knows it.
func peerUser(c net.Conn) (uint32, error) {
	return onSocket(c, func(fd int) (uint32, error) {
		who, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if err != nil {
			return 0, fmt.Errorf("who opened the connection: %w", err)
		}
		return userOfXucred(who.Version, who.Uid, who.Ngroups)
	})
}
