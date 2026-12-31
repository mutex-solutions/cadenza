//go:build linux || darwin

package cli

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// maxEnvironment is far more than the few variables a caller sends.
const maxEnvironment = 64 << 10

// listedStarts is how many starts of a key the server lists. The later ones it only counts.
const listedStarts = 100

// notSame is what a caller reads instead of an exit code where nothing ran
// because the program is another file than the one the person was asked about.
const notSame = -2

// endedBy is why a run was ended, in the words of a report.
type endedBy string

func (e endedBy) Error() string { return string(e) }

// unheard ends a run whose key can't be checked.
const unheard endedBy = w.Unheard

// notHeard is what a caller reads instead of an exit code then.
const notHeard = -3

func jobSignals() []os.Signal {
	return append(keyCancelSignals(), syscall.SIGQUIT, syscall.SIGWINCH, syscall.SIGUSR1, syscall.SIGUSR2)
}

func (k *keyAgent) follow(ctx context.Context, c *net.UnixConn, args keyArgs, reply keyReply) error {
	if !reply.Execute || !validKeyID(reply.ID) || !k.loggedIn() || k.clock.Awake() >= reply.Deadline {
		return k.refuse(w.Lost)
	}
	events := make(chan os.Signal, 8)
	signal.Notify(events, jobSignals()...)
	defer signal.Stop(events)
	if !k.a.sendJob(c) {
		return k.refuse(w.Lost)
	}
	_ = c.SetDeadline(time.Time{})
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go passSignals(ctx, c, events)
	var status int
	if !keyRead(c, &status) || status < notHeard || status == -1 || status > 255 {
		return k.refuse(w.Lost)
	}
	switch status {
	case notSame:
		return k.refuse(keyChanged)
	case notHeard:
		k.a.tell("%s\n", endedUnheard)
		return &exitError{code: 137}
	}
	if status != 0 {
		if says := ranWithout(status, args.Plan.Program, reply.Got, args.Op == "run"); says != "" {
			k.a.tell("%s\n", says)
		}
		return &exitError{code: status}
	}
	return nil
}

func passSignals(ctx context.Context, c *net.UnixConn, events <-chan os.Signal) {
	defer c.Close()
	for {
		select {
		case <-ctx.Done():
			return
		case s := <-events:
			if !keyWrite(c, s) {
				return
			}
		}
	}
}

// The input descriptor still refers to the caller's terminal, including its window size.
// Output descriptors go to the filters, never directly to the child.
func (a *App) sendJob(c *net.UnixConn) bool {
	var fds []int
	for _, stream := range []any{a.Stdin, a.Stdout, a.Stderr} {
		f, ok := stream.(*os.File)
		if !ok {
			return false
		}
		fds = append(fds, int(f.Fd()))
	}
	env := strings.Join(launch.Carried(os.Environ()), "\x00")
	if len(env) > maxEnvironment {
		return false
	}
	_, _, err := c.WriteMsgUnix([]byte{1}, unix.UnixRights(fds...), nil)
	if err != nil || binary.Write(c, binary.BigEndian, int64(len(env))) != nil {
		return false
	}
	_, err = c.Write([]byte(env))
	return err == nil
}

func jobStreams(c *net.UnixConn) []*os.File {
	control := make([]byte, unix.CmsgSpace(3*4))
	var tag [1]byte
	_, n, flags, _, err := c.ReadMsgUnix(tag[:], control)
	if err != nil {
		return nil
	}
	msgs, err := unix.ParseSocketControlMessage(control[:n])
	if err != nil {
		return nil
	}
	var files []*os.File
	for i := range msgs {
		fds, _ := unix.ParseUnixRights(&msgs[i])
		for _, fd := range fds {
			unix.CloseOnExec(fd)
			files = append(files, os.NewFile(uintptr(fd), "command stream"))
		}
	}
	if len(files) != 3 || tag[0] != 1 || flags&unix.MSG_CTRUNC != 0 {
		closeJob(files)
		return nil
	}
	return files
}

func closeJob(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// execute keeps the first and subsequent launches on the same path. Each job
// owns a connection until it reports its result. A timed helper keeps polling.
func (h *keeper) execute(ctx context.Context, c *net.UnixConn, start keyStart) bool {
	if !keyWrite(c, keyReply{ID: start.statement.ID, Until: h.until, Deadline: start.limit, Execute: true, Got: variableNames(h.plan)}) {
		return false
	}
	f, err := c.File()
	if err != nil {
		return false
	}
	conn := keyFileConn(f)
	if conn == nil {
		return false
	}
	started := h.started // the next start may count on while this one runs
	if h.once {
		say := h.runJob(ctx, conn, start, started)
		h.buffers.wipe() // before anything waits for the server
		say()
		return true
	}
	select {
	case h.slots <- struct{}{}:
		h.jobs.Go(func() {
			defer func() { <-h.slots }()
			h.reports.Go(h.runJob(ctx, conn, start, started))
		})
		return true
	default:
		_ = conn.Close()
		return false
	}
}

// running returns what reports that a start runs, at once and then again and
// again. The server counts a start by the first report that arrives; it needs
// the others only for a start it lists. started says which of the allowed starts
// this is, whatever its attempt number. This computer never counts more starts
// than the server, so a listed one is never left out. ctx ends with the
// command: a report that waits for the server must not hold up its end.
func (h *keeper) running(ctx context.Context, s w.Statement, started int) func() {
	arrived := false
	return func() {
		if arrived && started > listedStarts {
			return
		}
		if h.statement(ctx, w.Statement{Op: w.OpReport, ID: s.ID, Attempt: s.Attempt, Result: w.Running}) {
			arrived = true
		}
	}
}

// runJob gives back what says how the run ended, to the server and then to the
// caller. That needs no value any more.
func (h *keeper) runJob(ctx context.Context, c *net.UnixConn, start keyStart, started int) (say func()) {
	s := start.statement
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	files := jobStreams(c)
	env, ok := jobEnvironment(c)
	defer clear(env)
	if !ok || len(files) != 3 {
		return func() {
			defer c.Close()
			defer closeJob(files)
			h.reportEnd(ctx, s, launch.Ending{How: launch.NotStarted}, "")
		}
	}
	_ = c.SetDeadline(time.Time{})
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	signals := make(chan os.Signal, 8)
	var told atomic.Bool
	go receiveSignals(ctx, c, func() {
		if !told.Load() { // its command has ended; what that left may work on
			cancel(nil)
		}
	}, signals)
	go h.watchJob(ctx, cancel)
	if h.once {
		go h.watchStop(ctx, cancel, s.ID)
	}
	plan := h.plan
	plan.Program, plan.Argv, plan.Folder = s.Program, s.Argv, s.Folder
	action := launch.Action{
		Plan: plan, Values: h.values, Env: strings.Split(string(env), "\x00"),
		In: files[0], Out: files[1], Err: files[2], Signals: signals, Stop: ctx.Done(),
		Ready:   func() bool { return ctx.Err() == nil && h.loggedIn() && h.clock.Awake() < start.limit },
		Running: h.running(ctx, s, started),
		Room:    start.room,
		Files:   start.files,
		Mark:    h.mark() + kernel.NewID("run"),
		Once:    h.once,
		Told: func(code int) {
			told.Store(true)
			keyWrite(c, code)
		},
	}
	end := action.Run()
	var why endedBy
	_ = errors.As(context.Cause(ctx), &why)
	return func() {
		defer c.Close()
		defer closeJob(files) // whoever reads the output to its end finds the report made
		h.reportEnd(ctx, s, end, why)
		if end.How == launch.Changed {
			end.Code = notSame
		} else if end.How == launch.Cut && why == unheard {
			end.Code = notHeard
		}
		if !told.Load() {
			keyWrite(c, end.Code)
		}
	}
}

func jobEnvironment(c *net.UnixConn) (env []byte, ok bool) {
	var size int64
	if binary.Read(c, binary.BigEndian, &size) != nil || size < 0 || size > maxEnvironment {
		return nil, false
	}
	env = make([]byte, size)
	_, err := io.ReadFull(c, env)
	return env, err == nil
}

// reportEnd tells the server how a run ended, and why it was cut if it was.
func (h *keeper) reportEnd(ctx context.Context, s w.Statement, end launch.Ending, why endedBy) {
	r := w.Statement{Op: w.OpReport, ID: s.ID, Attempt: s.Attempt, Result: w.Failed, Status: end.Code}
	switch {
	case end.How == launch.Changed, end.How == launch.NotStarted:
		r.Result, r.Status = w.DidNotRun, 0
	case end.How == launch.Lost:
		r.Reason = w.Lost
	case end.How == launch.Cut:
		r.Reason = string(why)
	case end.Code == 0:
		r.Result = w.Worked
	}
	h.tell(context.WithoutCancel(ctx), r)
}

// mark names the runs of this key's name, so that one that outlived its helper
// is found by the next.
func (k *keyAgent) mark() string { return keyHash(k.path) + "." }

func receiveSignals(ctx context.Context, c *net.UnixConn, gone func(), events chan<- os.Signal) {
	defer gone()
	allowed := jobSignals()
	for {
		var s syscall.Signal
		if !keyRead(c, &s) || !slices.Contains(allowed, os.Signal(s)) {
			return
		}
		select {
		case events <- s:
		case <-ctx.Done():
			return
		}
	}
}

// watchJob ends a run with its time and with the sign-in. A start or report
// may still be waiting on the server then.
func (h *keeper) watchJob(ctx context.Context, cancel context.CancelCauseFunc) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := h.clock.Awake()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			now := h.clock.Awake()
			switch {
			case !h.loggedIn():
				cancel(endedBy(w.Stopped))
				return
			case !h.once && (now >= h.deadline || now < last):
				cancel(endedBy(w.Expired))
				return
			}
			last = now
		}
	}
}

// stopped is why the one use of a key has to end, "" if it may go on, and how
// long the server takes no other question.
func (h *keeper) stopped(ctx context.Context, id string) (why endedBy, wait time.Duration) {
	said := h.inUse(ctx, id)
	switch {
	case h.unheard(said):
		why = unheard
	case said.ok && said.state.State == w.Closed && said.state.Result == w.Stopped:
		why = w.Stopped
	}
	return why, said.wait
}

// watchStop ends the one run of a key given once as soon as the person stopped
// it, or blocked or removed the computer, or if that can't be heard any more.
// Its request is closed already, so only the word stopped counts.
func (h *keeper) watchStop(ctx context.Context, cancel context.CancelCauseFunc, id string) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var quiet time.Duration
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if h.clock.Awake() < quiet {
				continue
			}
			why, wait := h.stopped(ctx, id)
			if why != "" {
				cancel(why)
				return
			}
			quiet = h.clock.Awake() + wait
		}
	}
}
