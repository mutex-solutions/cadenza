//go:build unix

package caller

import (
	"os"

	"golang.org/x/sys/unix"
)

func inherited(fd int) *os.File {
	unix.CloseOnExec(fd) // what the helper starts doesn't get it
	return os.NewFile(uintptr(fd), "program above")
}
