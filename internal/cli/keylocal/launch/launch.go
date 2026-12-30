//go:build linux || darwin

package launch

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Action runs a program with the streams of the invoking command.
type Action struct {
	Plan     keywire.Request
	Env      []string // the caller's; only what Carried lets through is used
	Mark     string   // names this run in its environment, see Marked
	Signals  <-chan os.Signal
	Stop     <-chan struct{}
	Once     bool // what the program leaves behind ends with it, not with the time
	Values   [][]byte
	In       io.Reader
	Out, Err io.Writer
	Ready    func() bool
	Running  func()
	// Told hears the program's exit code if something of the run works on after
	// it ended and its output is out. May be nil.
	Told  func(code int)
	Room  *Room // the umask and limits it starts with, nil for this program's own
	Files Files // what the person was asked about; the zero value is not compared
}

// Ending is how a run ended.
type Ending struct {
	Code int // of the program; 137 where Stop or a loss ended something
	How  How
}

// How says what ended a run.
type How int

// The ends of a run.
const (
	ByItself   How = iota
	NotStarted     // nothing ran
	Changed        // nothing ran, for the program is another file now
	Cut            // Stop ended the program, or what it left running
	Lost           // somebody ended the process that watched over it
)

const (
	killed = 128 + int(syscall.SIGKILL)
	// worksOn is how long after its end a program's children count as ending
	// with it.
	worksOn = 200 * time.Millisecond
	// afterStop is how long output is still passed on after Stop: whoever reads
	// it may have ceased to, and the values must go.
	afterStop = time.Second
	// quietFor is how long no output came, after the program ended, before the
	// rest is not waited for.
	quietFor = 5 * time.Second
	// endFor is how long everything has to end after Stop. A program that runs
	// with more rights than this one can't be ended by it.
	endFor = 8 * time.Second
)

// passFor is how long output is passed on after the program ended at the most,
// for nobody may be reading it. Tests don't wait that long.
var passFor = 30 * time.Second

// Run returns once everything that came from the program has ended, as far as
// it can be found.
func (a Action) Run() Ending {
	cmd := &exec.Cmd{Dir: a.Plan.Folder, SysProcAttr: &syscall.SysProcAttr{Setpgid: true}}
	if a.Plan.Input { // or what the agent writes there could be more to do than its human saw
		cmd.Stdin = a.In
	}
	var input, writer *os.File
	if a.Plan.Method == keywire.Stdin {
		var err error
		input, writer, err = os.Pipe()
		if err != nil {
			return Ending{-1, NotStarted}
		}
		defer input.Close()
		defer writer.Close()
		cmd.Stdin = input
	}
	out, ow, err := os.Pipe()
	if err != nil {
		return Ending{-1, NotStarted}
	}
	defer out.Close()
	defer ow.Close()
	stderr, ew, err := os.Pipe()
	if err != nil {
		return Ending{-1, NotStarted}
	}
	defer stderr.Close()
	defer ew.Close()
	cmd.Stdout = ow
	cmd.Stderr = ew
	if !a.Ready() {
		return Ending{-1, NotStarted}
	}
	control, how := a.start(cmd)
	if how != ByItself {
		return Ending{-1, how}
	}
	defer control.Close()
	_ = ow.Close()
	_ = ew.Close()
	o := output{done: make(chan struct{}), stop: a.Stop, quit: make(chan struct{})}
	// Whatever reads a value ends before this returns: see output.
	o.pass(out, a.Out, a.Values)
	o.pass(stderr, a.Err, a.Values)
	if writer != nil {
		_ = input.Close()
		o.streams.Go(func() {
			defer writer.Close()
			for _, v := range a.Values {
				if _, err := writer.Write(v); err != nil {
					return
				}
				if _, err := writer.Write([]byte{'\n'}); err != nil {
					return
				}
			}
		})
	}
	return a.wait(cmd, control, writer, &o)
}

// wait stays with the run until its watcher says that nothing is left of it.
func (a Action) wait(cmd *exec.Cmd, control, writer *os.File, o *output) Ending {
	l := life{Action: a, cmd: cmd, control: control, writer: writer, out: o, gone: make(chan struct{}), told: make(chan struct{}), code: killed}
	codes := make(chan int, 1)
	go func() {
		defer close(l.gone)
		var code [1]byte
		if _, err := io.ReadFull(control, code[:]); err == nil {
			codes <- int(code[0])
			_, _ = io.Copy(io.Discard, control)
		}
	}()
	beat := time.NewTicker(30 * time.Second)
	defer beat.Stop()
	a.Running()
	for {
		select {
		case <-l.Stop:
			l.stop()
		case s := <-a.Signals:
			l.signal(s)
		case <-beat.C:
			a.Running()
		case <-l.giveUp:
			_ = cmd.Process.Kill()
			l.giveUp = nil
		case c := <-codes:
			l.hear(c)
		case <-l.gone:
			clean := finish(cmd)
			select {
			case c := <-codes: // both were there
				l.hear(c)
			default:
			}
			return l.over(clean)
		}
	}
}

// life is a run between its start and its end.
type life struct {
	Action
	cmd             *exec.Cmd
	control, writer *os.File
	out             *output
	gone            chan struct{} // the watcher ended, and with it all of the run
	told            chan struct{} // the last output is out
	giveUp          <-chan time.Time
	code            int
	ended           bool // the program itself did
	stopped, cut    bool // Stop came, and there was something to end
}

// end has the watcher end everything.
func (l *life) end() {
	_, _ = l.control.Write([]byte{0})
	l.giveUp = time.After(endFor)
}

func (l *life) stop() {
	l.Stop, l.stopped = nil, true
	l.cut = l.ended && !l.Once // what the program left running
	l.end()
}

func (l *life) signal(s os.Signal) {
	if n, ok := s.(syscall.Signal); ok && !l.ended && n > 0 && n < 128 {
		_, _ = l.control.Write([]byte{byte(n)})
	}
}

// hear takes the program's exit code. What it left behind may work on.
func (l *life) hear(code int) {
	l.code, l.ended = code, true
	l.cut = l.cut || l.stopped && code == killed
	close(l.out.done)
	if l.writer != nil {
		_ = l.writer.Close()
	}
	if l.Once && !l.stopped {
		l.end()
	}
	go func() {
		defer close(l.told)
		l.out.drain()
		if l.Once || l.Told == nil {
			return
		}
		select {
		case <-l.gone:
		case <-time.After(worksOn):
			l.Told(code)
		}
	}()
}

// over is how it ended. clean says that the watcher found nothing left.
func (l *life) over(clean bool) Ending {
	lost := !l.ended || !clean && !l.stopped && !l.Once
	if !l.ended {
		l.hear(killed)
	}
	<-l.told
	switch {
	case l.cut:
		return Ending{killed, Cut}
	case lost:
		return Ending{killed, Lost}
	}
	return Ending{l.code, ByItself}
}

// output passes on what a program writes, without the values. What works with
// the values is counted in streams and never waits for a reader: a write that
// may take for ever has a copy of its own, in which they are masked.
type output struct {
	streams sync.WaitGroup
	done    chan struct{} // the program ended
	stop    <-chan struct{}
	quit    chan struct{} // nobody waits for the rest
}

// errQuit is a write that nobody waited for.
var errQuit = errors.New("nobody waits for this output")

// relay writes for as long as somebody waits for it.
type relay struct {
	to   io.Writer
	quit <-chan struct{}
}

func (r relay) Write(p []byte) (int, error) {
	own, written := bytes.Clone(p), make(chan error, 1)
	go func() {
		_, err := r.to.Write(own)
		written <- err
	}()
	select {
	case err := <-written:
		return len(p), err
	case <-r.quit:
		return 0, errQuit
	}
}

func (o *output) pass(r *os.File, w io.Writer, values [][]byte) {
	passed := make(chan struct{})
	o.streams.Go(func() { defer close(passed); o.filter(r, relay{w, o.quit}, values) })
	// What a program left running may go on writing, and nobody reads it.
	go func() {
		select {
		case <-passed:
		case <-o.quit:
		}
		for {
			_ = r.SetReadDeadline(time.Time{})
			if _, err := io.Copy(io.Discard, r); !os.IsTimeout(err) { // the filter's last one may still count
				return
			}
		}
	}()
}

// drain waits for the last output, but not for ever. After it nothing reads the
// values any more: each filter ends within a read's deadline then.
func (o *output) drain() {
	o.last()
	close(o.quit)
	o.streams.Wait()
}

func (o *output) last() {
	drained := make(chan struct{})
	go func() { o.streams.Wait(); close(drained) }()
	select {
	case <-drained:
		return
	case <-time.After(passFor):
		return
	case <-o.stop:
	}
	select {
	case <-drained:
	case <-time.After(afterStop):
	}
}

// filter ends soon after stop or quit is closed.
func (o *output) filter(r *os.File, w io.Writer, values [][]byte) {
	buf := make([]byte, 16384)
	defer clear(buf)
	m := newMask(values, len(buf))
	defer func() { clear(m.pending[:cap(m.pending)]) }()
	var until time.Time
	for {
		select {
		case <-o.stop:
			return
		case <-o.quit:
			return
		default:
		}
		select {
		case <-o.done:
			if until.IsZero() {
				until = time.Now().Add(quietFor)
			}
		default:
		}
		_ = r.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		n, err := r.Read(buf)
		if n > 0 {
			until = time.Time{}
			m.feed(buf[:n])
			clear(buf[:n])
		}
		idle := os.IsTimeout(err)
		last := err != nil && !idle || !until.IsZero() && time.Now().After(until)
		if err := m.flush(w, last, idle); errors.Is(err, errQuit) {
			return
		} else if err != nil {
			_ = r.Close() // whoever read it is gone, and the program hears so
			return
		}
		if last {
			return
		}
	}
}

// controlPair is a private line to the process that watches over a run.
func controlPair() (ours, theirs *os.File, err error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	for _, fd := range fds {
		unix.CloseOnExec(fd)
	}
	_ = unix.SetNonblock(fds[0], true) // so that closing ends a read
	return os.NewFile(uintptr(fds[0]), "control"), os.NewFile(uintptr(fds[1]), "control"), nil
}
