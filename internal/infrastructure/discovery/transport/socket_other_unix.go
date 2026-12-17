//go:build unix && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !aix

package transport

import "syscall"

func setReuse(fd uintptr) error {
	return syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
}
