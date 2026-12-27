//go:build linux || darwin

package control

import (
	"errors"
	"net"
)

// onSocket asks the system about the unix connection c.
func onSocket(c net.Conn, ask func(fd int) (uint32, error)) (user uint32, err error) {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return 0, errors.New("not a unix connection")
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return 0, err
	}
	if failed := raw.Control(func(fd uintptr) { user, err = ask(int(fd)) }); failed != nil {
		return 0, failed
	}
	return user, err
}
