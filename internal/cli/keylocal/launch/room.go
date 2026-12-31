//go:build linux || darwin

package launch

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Room is the umask and the limits a program starts with. They belong to a
// whole process, so a copy of this command takes them and becomes the program:
// the helper itself keeps its own, for the other commands it runs.
type Room struct {
	Umask  int
	Limits []Limit
}

// Limit is one limit of the system, by its number there.
type Limit struct {
	What       int
	Soft, Hard uint64
}

// EnterArg starts the copy: `cadenza key --enter`. Only its two open files
// make it one.
const EnterArg = "--enter"

const enterPlan, enterFailed, enterControl, enterFolder = 3, 4, 5, 6

// What the copy says when it can't become the program.
const wordFailed, wordChanged = "failed", "changed"

// maxPlan is more than a command, its variables, its folders and the path of
// each argument can need.
const maxPlan = 16 << 20

type entering struct {
	Room    *Room // nil for the helper's own
	Files   Files // has to be the same still
	Program string
	Argv    []string
	Env     []string
	Keys    []string // the names of the values that follow, one each
}

// start starts the run's watcher, which starts a copy that becomes the program.
// The copy gets the values over a pipe, out of the memory they are kept in, so
// this process makes no copy of them. control is the line to the watcher;
// anything but ByItself means that the program doesn't run.
func (a Action) start(cmd *exec.Cmd) (control *os.File, how How) {
	control, theirs, err := controlPair()
	if err != nil {
		return nil, NotStarted
	}
	defer theirs.Close()
	if writeParts(control, [][]byte{[]byte(a.Mark)}) != nil { // it waits there for the watcher
		_ = control.Close()
		return nil, NotStarted
	}
	if how = a.startWith(cmd, theirs); how != ByItself {
		_ = control.Close()
		return nil, how
	}
	return control, ByItself
}

func (a Action) startWith(cmd *exec.Cmd, theirs *os.File) How {
	e := entering{Room: a.Room, Files: a.Files, Program: a.Plan.Program, Argv: a.Plan.Argv, Env: a.environment()}
	var values [][]byte
	if a.Plan.Method == keywire.Env {
		values = a.Values
		for _, f := range a.Plan.Fields {
			e.Keys = append(e.Keys, f.Name)
		}
	}
	plan, err := json.Marshal(e)
	if err != nil {
		return NotStarted
	}
	in, planned, err := os.Pipe()
	if err != nil {
		return NotStarted
	}
	defer planned.Close()
	defer in.Close()
	said, failed, err := os.Pipe()
	if err != nil {
		return NotStarted
	}
	defer said.Close()
	defer failed.Close()
	if cmd.Path, err = self(); err != nil {
		return NotStarted
	}
	cmd.Args, cmd.Env, cmd.ExtraFiles = []string{"cadenza", "key", EnterArg}, []string{}, []*os.File{in, failed, theirs}
	if len(a.Files) == 0 { // nothing is compared
		cmd.Dir = a.Plan.Folder
	} else if folder := a.Files.folder(); folder != nil { // this very one, whatever its path leads to by now
		cmd.ExtraFiles = append(cmd.ExtraFiles, folder)
	} else {
		return Changed
	}
	if startWatcher(cmd) != nil {
		return NotStarted
	}
	_ = in.Close()
	_ = failed.Close()
	_ = theirs.Close()
	err = writeParts(planned, append([][]byte{plan}, values...))
	_ = planned.Close()
	// The program closes this file by starting. A word in it says that it didn't.
	word, _ := io.ReadAll(said)
	if err == nil && len(word) == 0 {
		return ByItself
	}
	_ = cmd.Process.Kill()
	finish(cmd)
	if string(word) == wordChanged {
		return Changed
	}
	return NotStarted
}

// writeParts writes each part after its length.
func writeParts(w io.Writer, parts [][]byte) error {
	for _, p := range parts {
		if err := binary.Write(w, binary.BigEndian, uint32(len(p))); err != nil { //nolint:gosec // a plan or a value, both short
			return err
		}
		if _, err := w.Write(p); err != nil {
			return err
		}
	}
	return nil
}

func readPart(r io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if n > maxPlan {
		return nil, io.ErrUnexpectedEOF
	}
	part := make([]byte, n)
	_, err := io.ReadFull(r, part)
	return part, err
}

// Enter is the work of both copies: the watcher, which has the line to the
// helper, and the one that becomes the program. It returns only if this is
// neither, or if the program can't start.
func Enter() {
	for _, fd := range []int{enterPlan, enterFailed} {
		if !isKind(fd, unix.S_IFIFO) {
			return
		}
	}
	if isKind(enterControl, unix.S_IFSOCK) {
		entered := true
		if isKind(enterFolder, unix.S_IFDIR) {
			entered = unix.Fchdir(enterFolder) == nil
			_ = unix.Close(enterFolder)
		}
		if entered {
			watch(os.NewFile(enterControl, "control"))
		}
		_, _ = unix.Write(enterFailed, []byte(wordFailed))
		os.Exit(1)
	}
	failed := os.NewFile(enterFailed, "failed")
	defer failed.Close()
	word := wordFailed
	if errors.Is(enter(os.NewFile(enterPlan, "plan")), errChanged) {
		word = wordChanged
	}
	_, _ = failed.WriteString(word)
}

var errChanged = errors.New("the program is another file now")

// isKind also keeps the descriptor from the program.
func isKind(fd int, kind uint32) bool {
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || uint32(st.Mode)&unix.S_IFMT != kind { //nolint:unconvert // its type differs by system
		return false
	}
	unix.CloseOnExec(fd)
	return true
}

// enter becomes the program. Its memory is shut before a value is in it, and
// is gone with the start.
func enter(from io.Reader) error {
	restore, err := memory.ProtectCaller()
	if err != nil {
		return err
	}
	plan, err := readPart(from)
	if err != nil {
		return err
	}
	var e entering
	if err := json.Unmarshal(plan, &e); err != nil {
		return err
	}
	for _, name := range e.Keys {
		value, err := readPart(from)
		if err != nil {
			return err
		}
		e.Env = append(e.Env, name+"="+string(value))
	}
	if e.Room != nil {
		if err := e.Room.take(); err != nil {
			return err
		}
	}
	if err := restore(); err != nil {
		return err
	}
	held, err := hold(e.Program)
	if err != nil {
		held = nil // a system that starts it all the same says why not
	}
	if len(e.Files) > 0 {
		if !e.Files.Same() || held == nil {
			return errChanged
		}
		if info, err := held.Stat(); err != nil || !e.Files[0].stays(info) {
			return errChanged
		}
	}
	return become(e.Program, held, e.Argv, e.Env)
}

func (r Room) take() error {
	syscall.Umask(r.Umask)
	for _, l := range r.Limits {
		if err := syscall.Setrlimit(l.What, &syscall.Rlimit{Cur: l.Soft, Max: l.Hard}); err != nil {
			return err
		}
	}
	return nil
}
