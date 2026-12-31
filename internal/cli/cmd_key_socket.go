//go:build linux || darwin

package cli

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
)

// The public socket accepts run only. Automatic delivery is possible only
// through the inherited socket pair. Neither connection carries key values.
// keyUnfit says that nobody was asked: what the agent wrote is no request, e.g.
// a reason that is too long.
const keyUnfit = "unfit"

// keySandbox refuses a caller that is more shut in than the helper, before the
// server hears of a start.
const keySandbox = "sandbox"

// keyGone ends a key for a time whose agent has ended: nobody is left who could
// use it.
const keyGone = "gone"

// keyChanged refuses a program that isn't the file any more that it was when
// the person was asked.
const keyChanged = "changed"

// keyUnclear refuses a script before anybody is asked: it can't be told what
// would run it, so nobody could say either that it is still the same.
const keyUnclear = "unclear"

// keyShut is a program or script of which that can't be told for it can't be read.
const keyShut = "shut"

// keyUnsure refuses a command before anybody is asked where a word of it could
// change which program starts, or in which folder.
const keyUnsure = "unsure"

// keyThrough refuses, before anybody is asked, a program that nothing is given
// through.
const keyThrough = "through"

// keyNoFolder refuses a command before anybody is asked: the folder that it would
// run in isn't there.
const keyNoFolder = "no_folder"

// keyUnread says that the server took no request because it couldn't read it.
const keyUnread = "unread"

// keyTooLarge refuses a command before anybody is asked: its files are more
// than is read to tell whether they are still the same.
const keyTooLarge = "too_large"

type keyReply struct {
	ID, Error string
	Script    string     // with unclear and shut; with unsure the word, with through the program, with no_folder that one, with unfit the whole sentence
	By        string     // with unclear: the interpreter to name instead, "" if that isn't known; with unsure: the one whose option the word is, "" if it is none
	Why       launch.Why // with unsure: what works instead
	Execute   bool
	Got       []string // with Execute: names of variables the program gets by the question
	Notes     []string // what the agent should know before anybody is asked
	Until     int64
	Deadline  time.Duration
	Fits      int // how many fields of the page would fit, where not one is meant
	Filled    bool
	Pressed   bool          // the button, after that
	Submitted bool          // and the form was seen to go to the site
	SignedIn  bool          // the person says so; only for a passkey
	Wait      time.Duration // with too_many
}

func keyWrite(c io.Writer, v any) bool {
	b, e := json.Marshal(v)
	if e != nil || len(b) > 65535 {
		return false
	}
	if binary.Write(c, binary.BigEndian, uint16(len(b))) != nil { //nolint:gosec // bounded to 65535 above
		return false
	}
	_, e = c.Write(b)
	return e == nil
}

func keyRead(c io.Reader, v any) bool {
	var n uint16
	if binary.Read(c, binary.BigEndian, &n) != nil {
		return false
	}
	b := make([]byte, n)
	defer clear(b)
	_, e := io.ReadFull(c, b)
	return e == nil && json.Unmarshal(b, v) == nil
}

func keyPeer(c *net.UnixConn) bool {
	raw, e := c.SyscallConn()
	if e != nil {
		return false
	}
	ok := false
	e = raw.Control(func(fd uintptr) {
		var buf [1]byte
		_, _, err := unix.Recvfrom(int(fd), buf[:], unix.MSG_PEEK|unix.MSG_DONTWAIT)
		ok = err == unix.EAGAIN && keyOwner(int(fd))
	})
	return e == nil && ok
}

func keyFileConn(f *os.File) *net.UnixConn {
	defer f.Close()
	c, e := net.FileConn(f)
	if e != nil {
		return nil
	}
	u, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return nil
	}
	return u
}

// lockKey gives no file where another helper has the lock, and an error where
// nobody can have it. One that is only looked at is free again in a moment.
func lockKey(path string) (*os.File, error) {
	f, e := openLock(path)
	if e != nil {
		return nil, e
	}
	for until := time.Now().Add(longestLook); ; time.Sleep(2 * time.Millisecond) {
		if unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) == nil {
			return f, nil
		}
		if unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) != nil || time.Now().After(until) {
			_ = f.Close()
			return nil, nil //nolint:nilerr // no lock is an answer here: somebody else has it
		}
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
	}
}

// longestLook is for a command that was stopped while it looked.
const longestLook = 2 * time.Second

// lookAtLock gives the lock's file if no helper has it, and keeps others from
// starting one until that is closed.
func lookAtLock(path string) *os.File {
	f, e := openLock(path)
	if e != nil {
		return nil
	}
	if unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) != nil {
		_ = f.Close()
		return nil
	}
	return f
}

func openLock(path string) (*os.File, error) {
	return os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
}

func removeSocket(path string, original os.FileInfo) {
	if current, e := os.Lstat(path); e == nil && current.Mode()&os.ModeSocket != 0 && os.SameFile(original, current) {
		_ = os.Remove(path)
	}
}

func keyDial(path string) (*net.UnixConn, error) {
	c, e := net.DialTimeout("unix", path, time.Second)
	if e != nil {
		return nil, e
	}
	return c.(*net.UnixConn), nil
}

// helperVariables are all the helper gets from the environment of whoever asked
// first: where its files are, and how it reaches the server. Tests add theirs.
var helperVariables = []string{
	"CADENZA_AGENT_KEYS", "CADENZA_CONFIG_DIR", "XDG_CONFIG_HOME", "HOME", "TMPDIR", "XDG_RUNTIME_DIR",
	"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR",
}

func helperEnvironment() []string {
	env := []string{"PATH=/usr/bin:/bin"}
	for _, name := range helperVariables {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

func (k *keyAgent) spawn(lock *os.File, args keyArgs) *net.UnixConn {
	self, e := os.Executable()
	if e != nil {
		return nil
	}
	fds, e := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if e != nil {
		return nil
	}
	unix.CloseOnExec(fds[0])
	unix.CloseOnExec(fds[1])
	child := os.NewFile(uintptr(fds[1]), "keeper")
	defer child.Close()
	parent := keyFileConn(os.NewFile(uintptr(fds[0]), "caller"))
	if parent == nil {
		return nil
	}
	cmd := exec.Command(self, "key", "--server", k.server, "--keeper")
	cmd.Env = helperEnvironment()
	cmd.ExtraFiles = append([]*os.File{child, lock}, args.Above.Files()...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() != nil {
		_ = parent.Close()
		return nil
	}
	go func() { _ = cmd.Wait() }()
	_ = parent.SetDeadline(time.Now().Add(10 * time.Second))
	args.Plan.Agent = k.c.sess.Agent
	args.Plan.Session = k.c.sess.ID
	args.Plan.Helper = k.identity.ID()
	if !keyWrite(parent, args) {
		_ = parent.Close()
		return nil
	}
	return parent
}

// harden shuts the helper's memory. Tests let it fail.
var harden = memory.Harden

func (a *App) keeperChild(ctx context.Context, server string) error {
	if harden() != nil { // before the identity's own key is read
		return &exitError{code: 3}
	}
	launch.Adopt()
	c := keyFileConn(os.NewFile(3, "caller"))
	if c == nil {
		return &exitError{code: 3}
	}
	defer c.Close()
	// The program this helper starts doesn't get the lock: one that stays
	// behind would hold its name for as long as it runs.
	unix.CloseOnExec(4)
	lock := os.NewFile(4, "lock")
	defer lock.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	var args keyArgs
	if !keyRead(c, &args) {
		return &exitError{code: 3}
	}
	args.Above.Inherit(5)
	if !keyPeer(c) || args.Op != "use" && args.Op != "ask" {
		return &exitError{code: 3}
	}
	args.flags = &flags{values: map[string][]string{"server": {server}, "session": {args.Plan.Session}, "agent-name": {args.Plan.Agent}}}
	a.sweepBrowsers(ctx)
	k, e := a.keyAgent(ctx, args)
	if e != nil || k == nil || args.Plan.Helper != k.identity.ID() {
		return &exitError{code: 3}
	}
	stat, e := lock.Stat()
	current, err := os.Lstat(k.path + ".lock")
	if e != nil || err != nil || !os.SameFile(stat, current) || unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return &exitError{code: 3}
	}
	_ = c.SetDeadline(time.Time{})
	if tidy := k.keep(ctx, args, c); tidy != nil {
		_ = c.Close()
		_ = lock.Close()
		<-tidy
	}
	return nil
}

func (a *App) sweepBrowsers(ctx context.Context) {
	if state, e := a.keyState(); e != nil || !keyfill.SweepProfiles(ctx, state) {
		a.tell("A previous browser profile may still be there. Check the browsers folder.\n")
	}
}
