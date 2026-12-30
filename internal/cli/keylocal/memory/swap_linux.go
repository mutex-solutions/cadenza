package memory

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// SwapIsSafe reports whether nothing readable reaches a disk when the system
// swaps: every swap is encrypted or in memory only, or there is none. What it
// can't tell is not safe.
func SwapIsSafe() bool { return swapIsSafe("/", deviceOf) }

func swapIsSafe(root string, deviceOf func(file string) string) bool {
	list, err := os.ReadFile(filepath.Join(root, "proc/swaps"))
	if err != nil || !strings.HasPrefix(string(list), "Filename") {
		return false
	}
	for line := range strings.Lines(string(list)) {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] == "Filename" {
			continue
		}
		block := filepath.Join(root, "sys/class/block", filepath.Base(f[0]))
		if len(f) > 1 && f[1] == "file" {
			block = filepath.Join(root, "sys/dev/block", deviceOf(f[0]))
		}
		if !keptUnreadable(block, 0) {
			return false
		}
	}
	return true
}

// deviceOf is the number of the disk a file is on, which some file systems
// don't say.
func deviceOf(file string) string {
	info, err := os.Stat(file)
	if err != nil {
		return "unknown"
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "unknown"
	}
	return strconv.Itoa(int(unix.Major(st.Dev))) + ":" + strconv.Itoa(int(unix.Minor(st.Dev)))
}

// keptUnreadable reports whether a block device encrypts what it is given, is
// made only of such ones, or compresses it in memory.
func keptUnreadable(block string, depth int) bool {
	if device, err := filepath.EvalSymlinks(block); err == nil && strings.HasPrefix(filepath.Base(device), "zram") {
		disk, err := os.ReadFile(filepath.Join(device, "backing_dev"))
		return os.IsNotExist(err) || err == nil && strings.TrimSpace(string(disk)) == "none"
	}
	id, _ := os.ReadFile(filepath.Join(block, "dm/uuid"))
	for _, kind := range []string{"CRYPT-LUKS", "CRYPT-PLAIN"} {
		if strings.HasPrefix(string(id), kind) {
			return true
		}
	}
	below, err := os.ReadDir(filepath.Join(block, "slaves"))
	if err != nil || len(below) == 0 || depth > 8 {
		return false
	}
	for _, b := range below {
		if !keptUnreadable(filepath.Join(block, "slaves", b.Name()), depth+1) {
			return false
		}
	}
	return true
}
