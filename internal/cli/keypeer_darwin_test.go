package cli

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func newLibproc() *libproc { return &libproc{info: make([]byte, sockInfoSize)} }

// procErrno makes the system call below the library's, which hides the error.
func procErrno(call, pid, flavor, arg uintptr, size int) string {
	b := make([]byte, size)
	n, _, err := unix.Syscall6(unix.SYS_PROC_INFO, call, pid, flavor, arg, uintptr(unsafe.Pointer(&b[0])), uintptr(size)) //nolint:staticcheck // the library's own call doesn't say why it failed
	return fmt.Sprintf("%d (errno %d %v)", int(n), int(err), err)
}

func cInt(n int) int32 { return int32(n) } //nolint:gosec // G115: process numbers are small

// peerFacts is what each call says about the other end of c, which the process
// pid opened.
func peerFacts(c net.Conn, pid int) string {
	var s strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&s, "\n\t"+format, a...) }
	version, _ := exec.Command("sw_vers", "-productVersion").Output()
	say("macOS %s, %s, %s; user %d, really %d; this is process %d, the program %d", strings.TrimSpace(string(version)), runtime.GOARCH, runtime.Version(), os.Geteuid(), os.Getuid(), os.Getpid(), pid)
	say("looking for %s connected to %s", c.RemoteAddr(), c.LocalAddr())
	p := newLibproc()
	began := time.Now()
	pids := p.processes()
	say("proc_listpids: %d processes in %s, the program among them: %v, this one: %v", len(pids), time.Since(began),
		slices.Contains(pids, cInt(pid)), slices.Contains(pids, cInt(os.Getpid())))
	say("the call below it: %s", procErrno(1, procUIDOnly, uintptr(os.Geteuid()), 0, 64<<10))
	for _, of := range []int{pid, os.Getpid()} {
		began = time.Now()
		numbers := p.sockets(cInt(of))
		say("proc_pidinfo of %d: %d sockets %v in %s; the call below it: %s", of, len(numbers), numbers, time.Since(began), procErrno(2, uintptr(of), procListFDs, 0, 16<<10))
		for _, number := range numbers[:min(len(numbers), 20)] {
			began = time.Now()
			b := p.socket(cInt(of), number)
			took := time.Since(began)
			if b == nil {
				say("  socket %d: nothing in %s; the call below it: %s", number, took, procErrno(3, uintptr(of), procSocketInfo, uintptr(number), 4<<10)) //nolint:gosec // G115: a number of an open file
				continue
			}
			at, to, ok := connectionOf(b)
			say("  socket %d in %s: kind %d, version %d, state %d, read as %s to %s, %v", number, took, binary.LittleEndian.Uint32(b[sockKind:]), b[sockVersion], binary.LittleEndian.Uint32(b[sockState:]), at, to, ok)
			say("    from byte 136: %s", hex.EncodeToString(b[136:360]))
		}
	}
	if out, err := exec.Command("lsof", "-nP", "-a", "-iTCP", "-p", fmt.Sprintf("%d,%d", pid, os.Getpid())).CombinedOutput(); err != nil || len(out) > 0 { //nolint:gosec // G204: two numbers
		say("lsof, %v:\n%s", err, out)
	}
	return s.String()
}

// What a look costs with 500 more processes that each have 20 sockets. It says
// so with -v. The limit is far above what is expected: beyond it programs
// would stall.
func TestALookAmongManyProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("it starts 500 processes")
	}
	var files []*os.File
	for range 10 {
		pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, fd := range pair {
			unix.CloseOnExec(fd)
			f := os.NewFile(uintptr(fd), "socket")
			defer f.Close()
			files = append(files, f)
		}
	}
	started := 0
	for ; started < 500; started++ {
		cmd := exec.CommandContext(t.Context(), "/bin/sleep", "300")
		cmd.ExtraFiles = files
		if err := cmd.Start(); err != nil {
			t.Logf("no more than %d processes: %v", started, err)
			break
		}
		defer func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}()
	}
	_, _, taken := joined(t)
	at, to := plainAddr(taken.RemoteAddr().(*net.TCPAddr)), plainAddr(taken.LocalAddr().(*net.TCPAddr))
	p := newLibproc()
	pids, sockets := p.processes(), 0
	for _, pid := range pids {
		sockets += len(p.sockets(pid))
	}
	f := &socketFinder{system: p}
	timed := func(at, to string) (d time.Duration, found bool) {
		began := time.Now()
		left := f.look([]*socketAsk{{at: netip.MustParseAddrPort(at), to: netip.MustParseAddrPort(to), found: make(chan bool, 1)}})
		return time.Since(began), len(left) == 0
	}
	missing, foundMissing := timed("127.0.0.1:1", "127.0.0.1:2")
	first, foundFirst := timed(at.String(), to.String())
	again, foundAgain := timed(at.String(), to.String())
	about := fmt.Sprintf("%d started; %d processes of this user with %d sockets; looking for nobody's %s (found %v), for one behind all of them %s (found %v), again %s (found %v)",
		started, len(pids), sockets, missing, foundMissing, first, foundFirst, again, foundAgain)
	t.Log(about)
	if len(pids) < started || sockets < started*len(files) || foundMissing || !foundFirst || !foundAgain || missing > time.Second || again > 100*time.Millisecond {
		t.Errorf("%s%s", about, peerFacts(taken, os.Getpid()))
	}
}

// Processes that start and end while they are looked through are no trouble.
func TestALookWhileProcessesEnd(t *testing.T) {
	_, _, taken := joined(t)
	at, to := plainAddr(taken.RemoteAddr().(*net.TCPAddr)), plainAddr(taken.LocalAddr().(*net.TCPAddr))
	over := make(chan int)
	go func() {
		n := 0
		for range 100 {
			if exec.Command("/usr/bin/true").Run() == nil {
				n++
			}
		}
		over <- n
	}()
	for looks := 0; ; looks++ {
		// A new finder has found nobody yet: it goes through the newest first, and those end. One of them may
		// be found: until it runs its own program, a new process holds the sockets of the one that started it.
		f := &socketFinder{system: newLibproc()}
		if left := f.look([]*socketAsk{{at: at, to: to, found: make(chan bool, 1)}}); len(left) != 0 {
			t.Fatalf("look %d: %d not found, the last one is %d%s", looks, len(left), f.last, peerFacts(taken, os.Getpid()))
		}
		select {
		case n := <-over:
			if n != 100 || looks == 0 {
				t.Errorf("%d processes, %d looks", n, looks)
			}
			return
		default:
		}
	}
}

// Another user's process has nothing to say: root's first one is always there.
func TestAnotherUsersProcessIsClosedToUs(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may read everything")
	}
	p := newLibproc()
	if pids := p.processes(); slices.Contains(pids, 1) || len(p.sockets(1)) != 0 {
		t.Errorf("process 1 is among this user's %d: %v; its sockets: %v; the call below: %s", len(pids), slices.Contains(pids, 1), p.sockets(1), procErrno(2, 1, procListFDs, 0, 16<<10))
	}
}
