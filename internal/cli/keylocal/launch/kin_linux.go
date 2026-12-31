package launch

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// adopt makes this process the parent of every process that loses its own
// further down, also of one in a session of its own.
func adopt() bool { return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) == nil }

// childAttr: the program ends with its watcher, whoever ends that.
func childAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

func dup(from, to int) error { return unix.Dup3(from, to, 0) }

// kin on Linux: everything that is left is or becomes this process's child.
type kin struct{ childless bool }

func newFamily(pid int, _ string) *family { return &family{pid: pid} }

// reap takes note of children that ended. It gives the program's exit code
// once. That one's group is used only until then, for its number is free again.
func (f *family) reap() (code int, ended bool) {
	for {
		var st syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &st, syscall.WNOHANG, nil)
		if err == syscall.EINTR {
			continue
		}
		if pid <= 0 {
			f.childless = err == syscall.ECHILD
			return code, ended
		}
		if pid == f.pid && !f.ended {
			f.ended, ended = true, true
			if code = st.ExitStatus(); st.Signaled() {
				code = 128 + int(st.Signal())
			}
		}
	}
}

func (f *family) left() bool { return !f.childless }

// kill ends the children. Theirs become children by that, and are next. Nobody
// else has the number of a child that wasn't waited for.
func (f *family) kill() {
	if !f.ended {
		_ = syscall.Kill(-f.pid, syscall.SIGKILL)
	}
	for _, pid := range children() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

func processes() []int {
	dir, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer dir.Close()
	names, _ := dir.Readdirnames(-1)
	var all []int
	for _, name := range names {
		if pid, err := strconv.Atoi(name); err == nil {
			all = append(all, pid)
		}
	}
	return all
}

// children are this process's own, also those that ended and weren't waited for.
func children() []int {
	var own []int
	me := []byte(strconv.Itoa(os.Getpid()))
	for _, pid := range processes() {
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			continue
		}
		// The name before it may have spaces and brackets of its own.
		if _, rest, ok := bytes.Cut(stat[bytes.LastIndexByte(stat, ')')+1:], []byte(" ")); ok {
			if parts := bytes.Fields(rest); len(parts) > 1 && bytes.Equal(parts[1], me) {
				own = append(own, pid)
			}
		}
	}
	return own
}

// endStrays ends this process's children but the known ones, and theirs.
func endStrays(known map[int]bool) {
	for over := time.Now().Add(endFor); time.Now().Before(over); time.Sleep(2 * time.Millisecond) {
		left := false
		for _, pid := range children() {
			if known[pid] {
				continue
			}
			left = true
			_ = syscall.Kill(pid, syscall.SIGKILL)
			_, _ = syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
		}
		if !left {
			return
		}
	}
}

// EndMarked ends what still runs with a mark that begins like one of these. It is
// for what outlived both its watcher and its helper.
func EndMarked(marks ...string) {
	for _, pid := range processes() {
		if !marked(pid, marks...) {
			continue
		}
		// The handle is of whoever has the number now, so it is looked at again.
		h, err := unix.PidfdOpen(pid, 0)
		if err != nil {
			continue
		}
		if marked(pid, marks...) {
			_ = unix.PidfdSendSignal(h, unix.SIGKILL, nil, 0)
		}
		_ = unix.Close(h)
	}
}

func marked(pid int, marks ...string) bool {
	env, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	return err == nil && pid != os.Getpid() && hasMark(env, marks...)
}
