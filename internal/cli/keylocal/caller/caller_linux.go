package caller

import (
	"bufio"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
)

// process is what the kernel says of one, also where the process shuts its
// memory, as the command itself does: /proc/<pid>/ns can't be read then.
type process struct {
	inTree                         bool
	mounts, users, groups, network string
	label                          string // of AppArmor or SELinux, "" where neither is in use
	depth                          int    // of its process namespace, seen from here
	noNewPrivs, seccomp, filters   int
	umask                          int
	limits                         [len(limited)]unix.Rlimit
}

// limited are the limits a command takes from its caller. Core files are not
// among them: neither the helper nor what it starts writes any.
var limited = [...]int{
	unix.RLIMIT_CPU, unix.RLIMIT_FSIZE, unix.RLIMIT_STACK, unix.RLIMIT_RSS, unix.RLIMIT_NOFILE, unix.RLIMIT_MEMLOCK, unix.RLIMIT_LOCKS,
	unix.RLIMIT_SIGPENDING, unix.RLIMIT_MSGQUEUE, unix.RLIMIT_NICE, unix.RLIMIT_RTPRIO, unix.RLIMIT_RTTIME,
	// Last, for the program that sets them needs some room itself.
	unix.RLIMIT_DATA, unix.RLIMIT_AS, unix.RLIMIT_NPROC,
}

// Room compares the program at the other end of c with this one. It is false
// for one that is more shut in, in another place, or can't be looked at.
// Otherwise it gives the umask and the limits its command has to run with, nil
// where they are this program's own.
func (tree *Tree) Room(c *net.UnixConn) (*launch.Room, bool) {
	var their process
	pid, hold, err := peer(c)
	if err != nil {
		return nil, false
	}
	defer unix.Close(hold)
	their, err = look(pid)
	// Held and still running: the number was this program's the whole time.
	if err != nil || unix.PidfdSendSignal(hold, 0, nil, 0) != nil {
		return nil, false
	}
	own, err := look(os.Getpid())
	if err != nil {
		return nil, false
	}
	if own.restricted() {
		their.inTree = pid == os.Getpid() || tree.contains(pid)
	}
	if !their.asFree(own) || unix.PidfdSendSignal(hold, 0, nil, 0) != nil {
		return nil, false
	}
	return their.room(own), true
}

// peer is the program that made the connection, and a hold on it.
func peer(c *net.UnixConn) (pid, hold int, err error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	hold = -1
	if e := raw.Control(func(fd uintptr) {
		var cred *unix.Ucred
		if cred, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED); err != nil {
			return
		}
		if pid = int(cred.Pid); pid <= 0 { // it isn't seen from here
			err = errors.New("no such process")
			return
		}
		if hold, err = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_PEERPIDFD); err != nil {
			hold, err = unix.PidfdOpen(pid, 0) // before Linux 6.5
		}
	}); e != nil {
		return 0, 0, e
	}
	if err == nil {
		unix.CloseOnExec(hold)
	}
	return pid, hold, err
}

func look(pid int) (p process, err error) {
	dir := filepath.Join("/proc", strconv.Itoa(pid))
	status, err := os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		return p, err
	}
	if err := p.read(string(status)); err != nil {
		return p, err
	}
	for name, to := range map[string]*string{"uid_map": &p.users, "gid_map": &p.groups} {
		text, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return p, err
		}
		*to = string(text)
	}
	if p.mounts, err = firstLine(filepath.Join(dir, "mountinfo")); err != nil {
		return p, err
	}
	// Each network has files of its own, with numbers of their own.
	var st unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "net/dev"), &st); err != nil {
		return p, err
	}
	p.network = strconv.FormatUint(st.Ino, 10)
	label, err := os.ReadFile(filepath.Join(dir, "attr/current"))
	if err == nil {
		p.label = strings.Trim(string(label), "\x00\n")
	} else if !errors.Is(err, unix.EINVAL) && !errors.Is(err, os.ErrNotExist) { // what a system without them says
		return p, err
	}
	for i, what := range limited {
		if err := unix.Prlimit(pid, what, nil, &p.limits[i]); err != nil {
			return p, err
		}
	}
	return p, nil
}

// firstLine of mountinfo is the root's mount. Its number is no other mount's,
// so that another set of mounts, or another root, shows.
func firstLine(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil {
		return "", err
	}
	return line, nil
}

func (p *process) read(status string) error {
	fields := map[string]string{}
	for line := range strings.Lines(status) {
		name, value, _ := strings.Cut(line, ":")
		fields[name] = strings.TrimSpace(value)
	}
	p.depth = len(strings.Fields(fields["NSpid"]))
	umask, err := strconv.ParseInt(fields["Umask"], 8, 32)
	if err != nil || p.depth == 0 {
		return errors.New("a status without its umask or number")
	}
	p.umask = int(umask)
	for name, to := range map[string]*int{"NoNewPrivs": &p.noNewPrivs, "Seccomp": &p.seccomp} {
		if *to, err = strconv.Atoi(fields[name]); err != nil {
			return err
		}
	}
	// Before Linux 5.9 it says only that there is a filter.
	if p.filters, err = strconv.Atoi(fields["Seccomp_filters"]); err != nil && fields["Seccomp_filters"] != "" {
		return err
	}
	return nil
}

// asFree reports whether p may do what own may. Landlock has no word of its
// own here. Without rights of an administrator it needs NoNewPrivs, which
// shows; it doesn't show where own has that mark too. Of two labels nobody says
// here which allows more, so another one than own's has to be AppArmor's word
// for no rules at all.
func (p process) asFree(own process) bool {
	return (!own.restricted() || p.inTree) && p.mounts == own.mounts && p.users == own.users && p.groups == own.groups && p.network == own.network && p.depth == own.depth &&
		(p.label == own.label || p.label == "unconfined") && p.noNewPrivs <= own.noNewPrivs && p.seccomp == own.seccomp && p.filters <= own.filters
}

// room is what a command of p runs with where that isn't own's: p's umask, and
// p's limits as far as own may set them.
func (p process) room(own process) *launch.Room {
	r := launch.Room{Umask: p.umask}
	for i, what := range limited {
		l := unix.Rlimit{Cur: min(p.limits[i].Cur, own.limits[i].Max), Max: min(p.limits[i].Max, own.limits[i].Max)}
		if l != own.limits[i] {
			r.Limits = append(r.Limits, launch.Limit{What: what, Soft: l.Cur, Hard: l.Max})
		}
	}
	if p.umask == own.umask && len(r.Limits) == 0 {
		return nil
	}
	return &r
}

func (p process) restricted() bool { return p.noNewPrivs != 0 || p.seccomp != 0 || p.filters != 0 }
