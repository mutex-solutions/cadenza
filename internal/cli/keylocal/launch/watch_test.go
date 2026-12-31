//go:build linux || darwin

package launch

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// job is a run of a shell script for a key that is called TOKEN.
type job struct {
	t *testing.T
	Action
	dir   string
	stop  chan struct{}
	told  chan int
	ended chan Ending
}

// newJob: the script finds the job's folder in $1.
func newJob(t *testing.T, script string) *job {
	t.Helper()
	j := &job{t: t, dir: wholeDir(t), stop: make(chan struct{}), told: make(chan int, 1), ended: make(chan Ending, 1)}
	plan := keywire.Request{Method: keywire.Env, Fields: []keywire.Field{{Name: "TOKEN"}}, Program: "/bin/sh", Folder: "/", Argv: []string{"sh", "-c", script, "sh", j.dir}}
	j.Action = Action{Plan: plan, Mark: filepath.Base(j.dir) + ".x", Values: [][]byte{[]byte("testsecret")}, Out: io.Discard, Err: io.Discard, Stop: j.stop,
		Ready: func() bool { return true }, Running: func() {}, Told: func(code int) { j.told <- code }}
	return j
}

func (j *job) begin() *job {
	go func() { j.ended <- j.Run() }()
	return j
}

func (j *job) end() Ending {
	j.t.Helper()
	select {
	case e := <-j.ended:
		return e
	case <-time.After(20 * time.Second):
		j.t.Fatal("the run never ends")
		return Ending{}
	}
}

// pid is the number a process of the script wrote down, once it is there.
func (j *job) pid(name string) int {
	j.t.Helper()
	for range 1000 {
		b, _ := os.ReadFile(filepath.Join(j.dir, name))
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && bytes.HasSuffix(b, []byte("\n")) {
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	j.t.Fatalf("no process wrote %s", name)
	return 0
}

// alive: one that ended and that nobody waited for counts as gone.
func alive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	state, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // a number
	return err == nil && !strings.HasPrefix(strings.TrimSpace(string(state)), "Z")
}

func (j *job) gone(names ...string) {
	j.t.Helper()
	for _, name := range names {
		if pid := j.pid(name); alive(pid) {
			j.t.Errorf("%s still runs", name)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// leaves are the ways a script leaves something behind. Each writes its number
// down, and none keeps the output open.
var leaves = map[string]string{
	"in the background":        `(exec sleep 600) >/dev/null 2>&1 & echo $! >"$1/child"`,
	"that hears no ordinary":   `(trap '' TERM HUP INT; echo $$ >/dev/null; exec sleep 600) >/dev/null 2>&1 & echo $! >"$1/child"`,
	"in a session of its own":  `(exec setsid sh -c 'echo $$ >"$1/child"; exec sleep 600' sh "$1") >/dev/null 2>&1 & while ! test -s "$1/child"; do :; done`,
	"twice removed, no parent": `(setsid sh -c '(sh -c '"'"'echo $$ >"$1/child"; exec sleep 600'"'"' sh "$1") & exit 0' sh "$1") >/dev/null 2>&1; while ! test -s "$1/child"; do :; done`,
}

func skipWithoutSession(t *testing.T, script string) {
	t.Helper()
	if strings.Contains(script, "setsid") {
		if _, err := exec.LookPath("setsid"); err != nil {
			t.Skip("no setsid here")
		}
	}
}

// What a program leaves behind works on while the time runs, and ends with it.
func TestWhatAProgramLeavesEndsAtStop(t *testing.T) {
	for name, script := range leaves {
		t.Run(name, func(t *testing.T) {
			skipWithoutSession(t, script)
			j := newJob(t, script+"; exit 3").begin()
			if code := <-j.told; code != 3 {
				t.Errorf("the caller hears %d", code)
			}
			child := j.pid("child")
			select {
			case e := <-j.ended:
				t.Errorf("the run is over while its child works: %+v", e)
			case <-time.After(300 * time.Millisecond):
			}
			if !alive(child) {
				t.Error("the child ended before the time")
			}
			close(j.stop)
			if e := j.end(); e != (Ending{137, Cut}) {
				t.Errorf("ended %+v", e)
			}
			j.gone("child")
		})
	}
}

// A program may start something and end at once, while its watcher still looks
// through all processes: what it started is found all the same, every time.
func TestAChildOfAShortProgramIsNeverMissed(t *testing.T) {
	for i := range 25 {
		j := newJob(t, leaves["in the background"]+"; exit 3").begin()
		select {
		case <-j.told:
			close(j.stop)
			if e := j.end(); e != (Ending{137, Cut}) {
				t.Errorf("run %d ended %+v", i, e)
			}
		case e := <-j.ended:
			t.Errorf("run %d was over while its child worked: %+v", i, e)
		}
		if j.gone("child"); t.Failed() {
			return
		}
	}
}

// leave is a program that cuts every tie to its command but the mark: it starts
// itself in a session of its own, and only that copy stays. It isn't one of the
// system's, whose environment a Mac hides.
func leave(dir string) {
	if os.Getenv("LEFT") == "" {
		cmd := exec.Command(os.Args[0], "leave", dir) //nolint:gosec // this test program itself
		cmd.Env = append(os.Environ(), "LEFT=yes")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if cmd.Start() != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	_ = os.WriteFile(filepath.Join(dir, "child"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600) //nolint:gosec // the test's own folder
	time.Sleep(10 * time.Minute)
	os.Exit(0)
}

// By its mark a run finds what has no other tie to it, also where the first
// program hides its environment, as a Mac's own /bin/sh does.
func TestWhatOnlyHasTheMarkEndsWithItsRun(t *testing.T) {
	for _, once := range []bool{true, false} {
		j := newJob(t, "")
		j.Once = once
		j.Plan.Argv = []string{"sh", "-c", `"$1" leave "$2"; while ! test -s "$2/child"; do sleep 0.05; done; exit 3`, "sh", os.Args[0], j.dir}
		j.begin()
		child := j.pid("child")
		if !once {
			<-j.told
			if !alive(child) {
				t.Error("it ended before the time")
			}
			close(j.stop)
		}
		if e := j.end(); once && e != (Ending{3, ByItself}) || !once && e != (Ending{137, Cut}) {
			t.Errorf("once %t: ended %+v", once, e)
		}
		j.gone("child")
	}
}

// The watcher hears the mark first, and what is said later isn't lost.
func TestTheWatcherHearsTheMarkBeforeAnything(t *testing.T) {
	ours, theirs, err := controlPair()
	if err != nil {
		t.Fatal(err)
	}
	defer theirs.Close()
	if err := writeParts(ours, [][]byte{[]byte("name.run")}); err != nil {
		t.Fatal(err)
	}
	_, _ = ours.Write([]byte{15, 0})
	mark, said, err := orders(theirs)
	if err != nil || mark != "name.run" || <-said != 15 || <-said != 0 {
		t.Errorf("mark %q, %v", mark, err)
	}
	_ = ours.Close()
	if _, ok := <-said; ok {
		t.Error("the helper is gone, and nobody hears so")
	}
}

// A run is over by itself once the last of it is.
func TestARunLastsAsLongAsItsChildren(t *testing.T) {
	j := newJob(t, `(while test -e "$1/go"; do sleep 0.05; done) >/dev/null 2>&1 & exit 0`)
	hold := file(t, j.dir, "go", "")
	j.begin()
	<-j.told
	select {
	case e := <-j.ended:
		t.Errorf("over too early: %+v", e)
	case <-time.After(300 * time.Millisecond):
	}
	_ = os.Remove(hold)
	if e := j.end(); e != (Ending{0, ByItself}) {
		t.Errorf("ended %+v", e)
	}
}

// A key given once goes with the program it was given to.
func TestOnceLeavesNothing(t *testing.T) {
	for name, script := range leaves {
		t.Run(name, func(t *testing.T) {
			skipWithoutSession(t, script)
			j := newJob(t, script+"; exit 0")
			j.Once = true
			j.begin()
			if e := j.end(); e != (Ending{0, ByItself}) {
				t.Errorf("ended %+v", e)
			}
			j.gone("child")
		})
	}
}

// A program that ends the process watching over it ends too, with what it
// left, and the run says that it was lost.
func TestAProgramThatEndsItsWatcher(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a Mac tells nobody of the end of a parent")
	}
	Adopt()
	defer func() { watchers.Lock(); watchers.adopted = false; watchers.Unlock() }()
	script := leaves["twice removed, no parent"]
	skipWithoutSession(t, script)
	j := newJob(t, script+`; echo $$ >"$1/program"; kill -KILL "$PPID"; exec sleep 600`).begin()
	if e := j.end(); e != (Ending{137, Lost}) {
		t.Errorf("ended %+v", e)
	}
	j.gone("child", "program")
}

// The watcher ends everything when the helper is gone, however that went.
func TestARunEndsWithItsHelper(t *testing.T) {
	j := newJob(t, leaves["in the background"]+`; echo $$ >"$1/program"; exec sleep 600`)
	cmd := &exec.Cmd{Dir: "/", SysProcAttr: &syscall.SysProcAttr{Setpgid: true}}
	control, how := j.start(cmd)
	if how != ByItself {
		t.Fatal("not started")
	}
	j.pid("program")
	_ = control.Close()
	finish(cmd)
	j.gone("child", "program")
}

// Nobody else's process ends: not one of this process, and not one that a run
// of another name left.
func TestOnlyWhatCameFromTheRunEnds(t *testing.T) {
	// This test program itself: a Mac hides the environment of its own sleep.
	other := exec.Command(os.Args[0], "wait") //nolint:gosec // as said
	other.Env = []string{MarkName + "=another.x"}
	marked := exec.Command(os.Args[0], "wait") //nolint:gosec // as said
	marked.Env = []string{MarkName + "=mine.x"}
	for _, cmd := range []*exec.Cmd{other, marked} {
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	}
	j := newJob(t, `echo $$ >"$1/program"; exec sleep 600`).begin()
	j.pid("program")
	close(j.stop)
	j.end()
	if !alive(other.Process.Pid) || !alive(marked.Process.Pid) {
		t.Error("Stop ended a process of somebody else")
	}
	for range 200 { // until the new process has the environment it was given
		EndMarked("mine.")
		if !alive(marked.Process.Pid) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !alive(other.Process.Pid) || alive(marked.Process.Pid) {
		t.Errorf("by its mark: the other one runs %t, this one %t", alive(other.Process.Pid), alive(marked.Process.Pid))
	}
	EndMarked("")
	if !alive(other.Process.Pid) {
		t.Error("no mark means everybody")
	}
}

// fill writes to a pipe until it is full, and says how much that was: a system
// makes the pipes smaller of somebody who has many.
func fill(t *testing.T, pipe *os.File) (holds int) {
	t.Helper()
	fd := int(pipe.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.SetNonblock(fd, false) }()
	for some := make([]byte, 512); ; {
		n, err := syscall.Write(fd, some)
		if err == syscall.EAGAIN {
			return holds
		}
		if err != nil {
			t.Fatal(err)
		}
		holds += n
	}
}

// A program whose output nobody reads is over when it ends, not when somebody
// reads it.
func TestUnreadOutputHoldsNothing(t *testing.T) {
	was := passFor
	passFor = 300 * time.Millisecond
	defer func() { passFor = was }()
	for name, script := range map[string]string{
		"nobody reads":     `head -c "$2" /dev/zero; exit 4`,
		"a child goes on":  `(while :; do echo x; sleep 0.02; done) & echo $! >"$1/child"; exit 4`,
		"a child is quiet": `(exec sleep 600) & echo $! >"$1/child"; exit 4`,
	} {
		t.Run(name, func(t *testing.T) {
			reader, out, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			defer out.Close()
			holds := fill(t, out)
			j := newJob(t, script)
			// The program ends by itself only where all it says fits into a pipe. A busy
			// system gives a new one as little as a page, so it says less than that.
			j.Plan.Argv = append(j.Plan.Argv, strconv.Itoa(min(holds-holds/8, 4000)))
			j.Once, j.Out = true, out
			j.begin()
			if e := j.end(); e != (Ending{4, ByItself}) {
				t.Errorf("ended %+v", e)
			}
			if strings.Contains(script, "child") {
				j.gone("child")
			}
		})
	}
}

// barrier is a reader that takes no output until it is let go.
type barrier struct{ entered, open chan struct{} }

func (b barrier) Write(p []byte) (int, error) {
	b.entered <- struct{}{}
	<-b.open
	return len(p), nil
}

// Once a run is over nothing reads the values any more, also while the last of
// its output still waits for a reader: they are overwritten right after.
func TestNothingReadsTheValuesAfterARun(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	stop := make(chan struct{})
	held := barrier{make(chan struct{}, 1), make(chan struct{})}
	defer close(held.open)
	o := output{done: make(chan struct{}), stop: stop, quit: make(chan struct{})}
	value := []byte("testsecret")
	o.pass(r, held, [][]byte{value})
	if _, err := w.WriteString("a testsecret\n"); err != nil {
		t.Fatal(err)
	}
	<-held.entered // the output waits for its reader from here on
	close(o.done)
	close(stop)
	o.drain()
	ended := make(chan struct{})
	go func() { o.streams.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("a filter that has the values still waits for the reader")
	}
	clear(value) // with -race this finds one that reads on
}

// Whoever read the output is gone: the program hears so, as in any pipe.
func TestAReaderThatLeavesIsHeard(t *testing.T) {
	reader, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	_ = reader.Close()
	j := newJob(t, `while echo x; do :; done 2>/dev/null; exit 5`)
	j.Out = out
	if e := j.begin().end(); e.Code != 128+int(syscall.SIGPIPE) && e.Code != 5 {
		t.Errorf("ended %+v", e)
	}
}

// The program, the interpreter it names and the scripts it is given have to be
// the files that were there when the person was asked.
func TestAChangedProgramDoesNotRun(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(j *job, own, script string)
		runs   bool
	}{
		{"nothing", func(*job, string, string) {}, true},
		{"the program, in place", func(j *job, own, _ string) {
			f, err := os.OpenFile(own, os.O_WRONLY|os.O_APPEND, 0)
			if err != nil {
				j.t.Fatal(err)
			}
			_, _ = f.WriteString("x")
			_ = f.Close()
		}, false},
		{"the program, by another file", func(j *job, own, _ string) {
			whole, err := os.ReadFile(own)
			if err != nil {
				j.t.Fatal(err)
			}
			if err := os.Rename(file(j.t, j.dir, "other", string(whole)+"x"), own); err != nil {
				j.t.Fatal(err)
			}
		}, false},
		{"a script it is given, with the time of before", func(j *job, _, script string) {
			info, err := os.Stat(script)
			if err != nil {
				j.t.Fatal(err)
			}
			file(j.t, j.dir, "script", "#!/bin/sh\nexit 8\n")
			if err := os.Chtimes(script, info.ModTime(), info.ModTime()); err != nil {
				j.t.Fatal(err)
			}
		}, false},
		{"a script that is gone", func(_ *job, _, script string) { _ = os.Remove(script) }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := newJob(t, "")
			own := ownProgram(t, j.dir)
			script := file(t, j.dir, "script", "#!/bin/sh\nexit 6\n")
			j.Plan.Program, j.Plan.Argv, j.Plan.Folder = own, []string{"own", "script"}, j.dir
			j.Files = looked(t, j.Plan)
			if len(j.Files.paths()) != 3 || !j.Files.Same() {
				t.Fatalf("remembered %+v", j.Files)
			}
			c.change(j, own, script)
			if j.Files.Same() != c.runs {
				t.Errorf("the same: %t", !c.runs)
			}
			want := Ending{-1, Changed}
			if c.runs {
				want = Ending{6, ByItself}
			}
			if e := j.begin().end(); e != want {
				t.Errorf("ended %+v, want %+v", e, want)
			}
		})
	}
}

// Of a script that is the program itself the interpreter counts too.
func TestAChangedInterpreterIsNoticed(t *testing.T) {
	j := newJob(t, "")
	own := filepath.Join(j.dir, "sh")
	if err := os.Rename(ownProgram(t, j.dir), own); err != nil {
		t.Fatal(err)
	}
	j.Plan.Program = file(t, j.dir, "script", "#!"+own+"\nexit 6\n")
	j.Plan.Argv, j.Files = []string{"script"}, nil
	j.Files = looked(t, j.Plan)
	if paths := j.Files.paths(); len(paths) != 2 || paths[1] != own {
		t.Fatalf("remembered %+v", j.Files)
	}
	if e := j.begin().end(); e != (Ending{6, ByItself}) {
		t.Errorf("ended %+v", e)
	}
	if err := os.Rename(file(t, j.dir, "other", "another one"), own); err != nil {
		t.Fatal(err)
	}
	if j.Files.Same() {
		t.Error("nobody noticed the interpreter")
	}
}

// The program runs in the very folder that was looked at, whatever the path of
// the plan leads to at the moment of the start.
func TestTheProgramRunsInTheFolderThatWasLookedAt(t *testing.T) {
	j := newJob(t, "")
	work, other := folder(t, j.dir, "work"), folder(t, j.dir, "other")
	file(t, work, "code", "6")
	file(t, other, "code", "9")
	j.Plan.Program, j.Plan.Argv, j.Plan.Folder = "/bin/sh", []string{"sh", "-c", "read code <code; exit $code"}, work
	j.Files = looked(t, j.Plan)
	j.Plan.Folder = other // as if it led there for just that moment
	if e := j.begin().end(); e != (Ending{6, ByItself}) {
		t.Errorf("ended %+v", e)
	}
}
