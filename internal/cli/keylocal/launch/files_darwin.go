package launch

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func times(st *syscall.Stat_t) (changed, wrote [2]int64) {
	return [2]int64{st.Ctimespec.Sec, st.Ctimespec.Nsec}, [2]int64{st.Mtimespec.Sec, st.Mtimespec.Nsec}
}

func hold(path string) (*os.File, error) {
	return os.OpenFile(path, unix.O_EVTONLY, 0)
}

// become turns this process into the program. A Mac starts a program only by
// its name, so between the last look and the start there is a moment.
func become(path string, _ *os.File, argv, env []string) error {
	return syscall.Exec(path, argv, env)
}

// kindOfSystem reports whether a file is none of a disk, but a device.
func kindOfSystem(path string) bool {
	var st unix.Statfs_t
	return unix.Statfs(path, &st) == nil && unix.ByteSliceToString(st.Fstypename[:]) == "devfs"
}
