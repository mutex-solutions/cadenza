//go:build linux || darwin

package launch

import (
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// A run has a process of its own that watches over it: a copy of this command
// between the helper and the program. It never reads a value. It outlives the
// program's own process for as long as something of the run is left, and ends
// all of that when the helper says so, or when the helper itself is gone.

// lookEvery is how often a watcher looks for itself, beside being told.
const lookEvery = time.Second

// watch starts the program as this process's child and stays until nothing of
// the run is left. It ends the process.
func watch(control *os.File) {
	runtime.LockOSThread() // the program is told of the end of the thread that started it
	adopt()
	children := make(chan os.Signal, 1)
	heedNoSignal()
	signal.Notify(children, syscall.SIGCHLD)
	pid, err := startProgram()
	if err != nil {
		return
	}
	letGo()
	said := orders(control)
	f := newFamily(pid)
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	var over time.Time // when what is left is given up
	for {
		if code, ended := f.reap(); ended {
			_, _ = control.Write([]byte{byte(code)}) //nolint:gosec // an exit code
		}
		if !f.left() {
			os.Exit(0)
		}
		if !over.IsZero() {
			if time.Now().After(over) {
				os.Exit(1)
			}
			f.kill()
			time.Sleep(2 * time.Millisecond)
			continue
		}
		select {
		case b, ok := <-said:
			if !ok || b == 0 {
				over = time.Now().Add(endFor - 2*time.Second)
			} else if !f.ended {
				_ = syscall.Kill(-pid, syscall.Signal(b))
			}
		case <-children:
		case <-tick.C:
		}
	}
}

// heedNoSignal: a signal to this process is for the program or a mistake. What
// was ignored when it started stays so, for the program too.
func heedNoSignal() {
	calls := make(chan os.Signal, 8)
	caught := []os.Signal{syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGPIPE, syscall.SIGALRM}
	for _, s := range []os.Signal{syscall.SIGHUP, syscall.SIGINT} {
		if !signal.Ignored(s) {
			caught = append(caught, s)
		}
	}
	signal.Notify(calls, caught...)
	go func() {
		for range calls {
		}
	}()
}

// startProgram starts the copy that becomes the program.
func startProgram() (pid int, err error) {
	program, err := self()
	if err != nil {
		return 0, err
	}
	pid, err = syscall.ForkExec(program, []string{"cadenza", "key", EnterArg}, &syscall.ProcAttr{
		Env: []string{}, Files: []uintptr{0, 1, 2, enterPlan, enterFailed}, Sys: childAttr(),
	})
	if err == nil {
		_ = unix.Close(enterPlan)
		_ = unix.Close(enterFailed)
	}
	return pid, err
}

// orders are what the helper says: a signal for the program, or 0 for the end.
// They are over when the helper is.
func orders(control *os.File) <-chan byte {
	said := make(chan byte)
	go func() {
		var b [1]byte
		for {
			if n, _ := control.Read(b[:]); n != 1 {
				close(said)
				return
			}
			said <- b[0]
		}
	}()
	return said
}

// letGo gives the program's streams and folder back, so that their ends show.
func letGo() {
	if null, err := unix.Open(os.DevNull, unix.O_RDWR|unix.O_CLOEXEC, 0); err == nil {
		for fd := range 3 {
			_ = dup(null, fd)
		}
		_ = unix.Close(null)
	}
	_ = os.Chdir("/")
}

// family is what came from one program: its own process first. That one's
// group is used only until it was reaped, for then its number is free again.
type family struct {
	pid   int
	ended bool
	kin
}

// reap takes note of children that ended. It gives the program's exit code
// once.
func (f *family) reap() (code int, ended bool) {
	f.look()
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

// watchers are the runs this process started. Any other child of it is one
// that a watcher left behind when somebody ended it.
var watchers = struct {
	sync.Mutex
	pids    map[int]bool
	adopted bool
}{pids: map[int]bool{}}

// Adopt makes this process the parent of what its runs leave behind, where the
// system can. Only the helper may ask for it: its other children are ended.
func Adopt() {
	watchers.Lock()
	defer watchers.Unlock()
	watchers.adopted = adopt()
}

func startWatcher(cmd *exec.Cmd) error {
	watchers.Lock()
	defer watchers.Unlock()
	err := cmd.Start()
	if err == nil {
		watchers.pids[cmd.Process.Pid] = true
	}
	return err
}

// finish waits for a watcher that is ending, and ends what it left. It reports
// whether there was nothing.
func finish(cmd *exec.Cmd) bool {
	_ = cmd.Wait()
	watchers.Lock()
	defer watchers.Unlock()
	delete(watchers.pids, cmd.Process.Pid)
	if watchers.adopted {
		endStrays(watchers.pids)
	}
	return cmd.ProcessState.Success()
}
