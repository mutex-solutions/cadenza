package control

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"syscall"
)

// firstHandedOver is the number of the first file systemd hands over.
const firstHandedOver = 3

// handedOver is the one socket systemd started this process with. What told of
// it is taken out of the environment.
func handedOver() (*os.File, error) {
	pid, count := os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS")
	for _, name := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES", "LISTEN_PIDFDID"} {
		if err := os.Unsetenv(name); err != nil {
			return nil, err
		}
	}
	if pid != strconv.Itoa(os.Getpid()) || count != "1" {
		return nil, errors.New("systemd handed over no control socket; start cadenza-keyhelper.socket")
	}
	return os.NewFile(firstHandedOver, "control socket"), nil
}

// peerUser is the user who opened the connection, as the kernel knows it.
func peerUser(c net.Conn) (uint32, error) {
	return onSocket(c, func(fd int) (uint32, error) {
		who, err := syscall.GetsockoptUcred(fd, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if err != nil {
			return 0, fmt.Errorf("who opened the connection: %w", err)
		}
		return who.Uid, nil
	})
}
