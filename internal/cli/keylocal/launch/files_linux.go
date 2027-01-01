package launch

import (
	"debug/elf"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

func times(st *syscall.Stat_t) (changed, wrote [2]int64) {
	return [2]int64{st.Ctim.Sec, st.Ctim.Nsec}, [2]int64{st.Mtim.Sec, st.Mtim.Nsec} //nolint:unconvert // their type differs by processor
}

// hold opens a file that may be run but not read, too.
func hold(path string) (*os.File, error) {
	return os.OpenFile(path, unix.O_PATH, 0)
}

// become turns this process into the program: from the very file that was
// looked at, where that is as good as its name.
func become(path string, held *os.File, argv, env []string) error {
	if held != nil && goesByItself(path, held) {
		_ = syscall.Exec(handle(held), argv, env) //nolint:gosec // as below
	}
	return syscall.Exec(path, argv, env)
}

func handle(f *os.File) string { return "/proc/self/fd/" + strconv.Itoa(int(f.Fd())) }

// goesByItself is false for a program that needs the name it was started by: a
// script, whose interpreter opens it, one for another processor, whose emulator
// does, and one of several names, which does by its name what it does.
func goesByItself(path string, held *os.File) bool {
	info, err := held.Stat()
	if err != nil {
		return false
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || st.Nlink != 1 {
		return false
	}
	if whole, err := filepath.EvalSymlinks(path); err != nil || filepath.Base(whole) != filepath.Base(path) {
		return false
	}
	own, err := elf.Open("/proc/self/exe")
	if err != nil {
		return false
	}
	defer own.Close()
	its, err := elf.Open(handle(held))
	if err != nil {
		return false
	}
	defer its.Close()
	return its.Machine == own.Machine && its.Class == own.Class
}

// kindOfSystem reports whether a file is none of a disk, but one in which Linux shows
// itself, wherever that is mounted.
func kindOfSystem(path string) bool {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return false
	}
	switch uint32(st.Type) { //nolint:gosec // its size differs by processor
	case unix.PROC_SUPER_MAGIC, unix.SYSFS_MAGIC, unix.CGROUP_SUPER_MAGIC, unix.CGROUP2_SUPER_MAGIC, unix.DEBUGFS_MAGIC, unix.TRACEFS_MAGIC, unix.SECURITYFS_MAGIC:
		return true
	}
	return false
}
