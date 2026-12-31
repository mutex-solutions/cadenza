package launch

import (
	"bytes"
	"encoding/binary"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// adopt: a Mac gives what loses its parent to the system, never to this process.
func adopt() bool { return false }

func childAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func dup(from, to int) error { return unix.Dup2(from, to) }

// kin on a Mac is what was seen to come from the program: by its parent, by the
// program's group and by the run's mark. A number counts only together with the
// time its process started.
//
// The program is never waited for: as long as it isn't, nobody else gets its
// number, so its group stays what came from it, also what it left behind while
// this process looked elsewhere.
type kin struct {
	mark   string
	seen   map[process]bool
	here   []process // of the last look
	unsure bool      // that one failed
}

type process struct {
	pid   int
	since unix.Timeval
}

// newFamily is told the mark: a Mac hides the environment of its own programs,
// /bin/sh among them, so it can't be read from the first one.
func newFamily(pid int, mark string) *family {
	return &family{pid: pid, kin: kin{mark: mark, seen: map[process]bool{}}}
}

func list() ([]unix.KinfoProc, error) {
	return unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
}

func is(p unix.KinfoProc) process { return process{int(p.Proc.P_pid), p.Proc.P_starttime} }

// reap gives the program's exit code once. What it left behind is looked for
// after that: then all of it is there.
func (f *family) reap() (code int, ended bool) {
	if !f.ended {
		code, ended = exited(f.pid)
		f.ended = ended
	}
	f.look()
	return code, ended
}

// exited is how a child ended, if it did. It stays to be waited for.
func exited(pid int) (code int, ended bool) {
	const byPid, itEnded = 1, 1 // P_PID, CLD_EXITED
	var info struct {
		_                      [2]int32
		how, pid, user, status int32
		_                      [20]int64
	}
	for {
		_, _, err := syscall.Syscall6(syscall.SYS_WAITID, byPid, uintptr(pid), uintptr(unsafe.Pointer(&info)), unix.WEXITED|unix.WNOHANG|unix.WNOWAIT, 0, 0)
		switch {
		case err == syscall.EINTR:
		case err != 0:
			return killed, true // it isn't there
		case info.pid == 0:
			return 0, false
		case info.how == itEnded:
			return int(info.status) & 0xff, true
		default:
			return 128 + int(info.status), true
		}
	}
}

func (f *family) look() {
	all, err := list()
	if f.unsure = err != nil; f.unsure {
		return
	}
	f.here = f.here[:0]
	for _, p := range f.of(all, os.Getpid(), func(pid int) bool { return marked(pid, f.mark) }) {
		f.seen[p] = true
		f.here = append(f.here, p)
	}
}

// of are those of all that belong to the family and still run. What only has
// the mark may have started others that don't: their parent says so.
func (f *family) of(all []unix.KinfoProc, me int, marked func(int) bool) (found []process) {
	const zombie = 5
	kids := map[int][]unix.KinfoProc{}
	var next []unix.KinfoProc
	for _, p := range all {
		kids[int(p.Eproc.Ppid)] = append(kids[int(p.Eproc.Ppid)], p)
		if f.seen[is(p)] || int(p.Eproc.Pgid) == f.pid {
			next = append(next, p)
		}
	}
	next = append(next, kids[me]...)
	done := map[int]bool{me: true}
	follow := func() {
		for len(next) > 0 {
			p := next[0]
			next = next[1:]
			pid := int(p.Proc.P_pid)
			if done[pid] {
				continue
			}
			done[pid] = true
			if p.Proc.P_stat != zombie {
				found = append(found, is(p))
			}
			next = append(next, kids[pid]...)
		}
	}
	follow()
	for _, p := range all {
		if pid := int(p.Proc.P_pid); !done[pid] && marked(pid) {
			next = append(next, p)
			follow()
		}
	}
	return found
}

func (f *family) left() bool {
	if !f.ended || f.unsure || len(f.here) > 0 {
		return true
	}
	f.look()
	return f.unsure || len(f.here) > 0
}

// kill first stops all of them: whoever ends takes along the only sign that a
// child was its own, and none may start another one meanwhile.
func (f *family) kill() {
	for range 8 {
		known := len(f.seen)
		f.signal(syscall.SIGSTOP)
		if f.look(); len(f.seen) == known {
			break
		}
	}
	f.signal(syscall.SIGKILL)
}

func (f *family) signal(s syscall.Signal) {
	_ = syscall.Kill(-f.pid, s)
	for _, p := range f.here {
		p.signal(s)
	}
}

// signal looks once more whose number it is. A Mac has no handle to a process.
func (p process) signal(s syscall.Signal) {
	if now, err := unix.SysctlKinfoProc("kern.proc.pid", p.pid); err == nil && is(*now) == p {
		_ = syscall.Kill(p.pid, s)
	}
}

func endStrays(map[int]bool) {}

// EndMarked ends what still runs with a mark that begins like one of these.
func EndMarked(marks ...string) {
	all, _ := list()
	for _, p := range all {
		if marked(int(p.Proc.P_pid), marks...) {
			is(p).signal(syscall.SIGKILL)
		}
	}
}

func environ(pid int) []byte {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil
	}
	return afterArguments(b)
}

// afterArguments is the environment in what a Mac says of a process: before it
// stand the number of the arguments, the path of the program, some zeros and
// the arguments, one of which may look like a variable.
func afterArguments(b []byte) []byte {
	if len(b) < 4 {
		return nil
	}
	count := binary.LittleEndian.Uint32(b)
	_, b, _ = bytes.Cut(b[4:], []byte{0})
	b = bytes.TrimLeft(b, "\x00")
	for ; count > 0 && len(b) > 0; count-- {
		_, b, _ = bytes.Cut(b, []byte{0})
	}
	return b
}

func marked(pid int, marks ...string) bool {
	return pid != os.Getpid() && hasMark(environ(pid), marks...)
}
