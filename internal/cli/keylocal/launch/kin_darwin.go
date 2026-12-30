package launch

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// adopt: a Mac gives what loses its parent to the system, never to this process.
func adopt() bool { return false }

func childAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func dup(from, to int) error { return unix.Dup2(from, to) }

// kin on a Mac is what was seen to come from the program: by its parent, by the
// program's group while that is there, and by the run's mark. A number counts
// only together with the time its process started.
type kin struct {
	childless bool
	mark      string
	seen      map[process]bool
	here      []process // of the last look
}

type process struct {
	pid   int
	since unix.Timeval
}

func newFamily(pid int) *family {
	return &family{pid: pid, kin: kin{seen: map[process]bool{}}}
}

func list() []unix.KinfoProc {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil
	}
	return all
}

func is(p unix.KinfoProc) process { return process{int(p.Proc.P_pid), p.Proc.P_starttime} }

func (f *family) look() {
	all := list()
	kids := map[int][]unix.KinfoProc{}
	var next []unix.KinfoProc
	me := os.Getpid()
	for _, p := range all {
		kids[int(p.Eproc.Ppid)] = append(kids[int(p.Eproc.Ppid)], p)
		if f.seen[is(p)] || !f.ended && int(p.Eproc.Pgid) == f.pid {
			next = append(next, p)
		}
	}
	next = append(next, kids[me]...)
	f.here = nil
	done := map[int]bool{me: true}
	for len(next) > 0 {
		p := next[0]
		next = next[1:]
		if done[int(p.Proc.P_pid)] {
			continue
		}
		done[int(p.Proc.P_pid)] = true
		f.seen[is(p)] = true
		f.here = append(f.here, is(p))
		next = append(next, kids[int(p.Proc.P_pid)]...)
	}
	if f.mark == "" {
		f.mark = markOf(f.pid)
	}
	if f.mark == "" {
		return
	}
	for _, p := range all {
		if pid := int(p.Proc.P_pid); !done[pid] && marked(pid, f.mark) {
			f.seen[is(p)] = true
			f.here = append(f.here, is(p))
		}
	}
}

func (f *family) left() bool {
	if !f.childless {
		return true
	}
	f.look()
	return len(f.here) > 0
}

func (f *family) kill() {
	if !f.ended {
		_ = syscall.Kill(-f.pid, syscall.SIGKILL)
	}
	for _, p := range f.here {
		end(p)
	}
}

// end looks once more whose number it is. A Mac has no handle to a process.
func end(p process) {
	if now, err := unix.SysctlKinfoProc("kern.proc.pid", p.pid); err == nil && is(*now) == p {
		_ = syscall.Kill(p.pid, syscall.SIGKILL)
	}
}

func endStrays(map[int]bool) {}

// EndMarked ends what still runs with a mark that begins like this one.
func EndMarked(mark string) {
	for _, p := range list() {
		if marked(int(p.Proc.P_pid), mark) {
			end(is(p))
		}
	}
}

func environ(pid int) []byte {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil
	}
	return b
}

func marked(pid int, mark string) bool { return pid != os.Getpid() && hasMark(environ(pid), mark) }

func markOf(pid int) string { return markIn(environ(pid)) }
