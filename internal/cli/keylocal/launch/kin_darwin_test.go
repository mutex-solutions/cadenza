package launch

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// What only has the mark may have children that have no sign of their own: they
// belong to the run in the same look, for the next one may come too late.
func TestTheChildrenOfAMarkedProcessBelongToTheRun(t *testing.T) {
	process := func(pid, parent, group int32, state int8) (p unix.KinfoProc) {
		p.Proc.P_pid, p.Proc.P_stat, p.Eproc.Ppid, p.Eproc.Pgid = pid, state, parent, group
		return p
	}
	all := []unix.KinfoProc{
		process(20, 10, 20, 5),                         // the program: it ended
		process(21, 1, 20, 2),                          // left in its group
		process(32, 31, 32, 2), process(31, 30, 31, 2), // below the marked one
		process(30, 1, 30, 2),
		process(40, 1, 40, 2), process(41, 40, 41, 2), // somebody else's
	}
	var pids []int
	for _, p := range newFamily(20, "run").of(all, 10, func(pid int) bool { return pid == 30 }) {
		pids = append(pids, p.pid)
	}
	if slices.Sort(pids); !slices.Equal(pids, []int{21, 30, 31, 32}) {
		t.Errorf("found %v", pids)
	}
}

// An argument that looks like the mark is only an argument, also behind an empty
// one. The variable itself counts.
func TestAnArgumentIsNotTheMark(t *testing.T) {
	start := func(env string, args ...string) int {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestStaysForItsParent$", "--"}, args...)...) //nolint:gosec // this test program itself
		cmd.Env = []string{"MARKED=yes", env}
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
		return cmd.Process.Pid
	}
	if marked(start("OTHER=1", "", MarkName+"=own.run"), "own.") {
		t.Error("an argument counts")
	}
	if !marked(start(MarkName+"=own.run"), "own.") {
		t.Error("the variable doesn't count")
	}
	raw := func(args ...string) []byte {
		b := binary.LittleEndian.AppendUint32(nil, uint32(len(args))) //nolint:gosec // a few
		b = append(b, "/bin/tool\x00\x00\x00\x00"...)
		for _, s := range append(args, "A=1", MarkName+"=own.run") {
			b = append(append(b, s...), 0)
		}
		return b
	}
	if hasMark(afterArguments(raw("tool", MarkName+"=other.run", "")), "other.") {
		t.Error("a whole argument counts")
	}
	for _, args := range [][]string{{"tool"}, {"tool", "", MarkName + "=other.run"}, {"tool", "", ""}} {
		if !hasMark(afterArguments(raw(args...)), "own.") {
			t.Errorf("%q hide the variable", args)
		}
	}
	for _, b := range [][]byte{nil, {1}, {9, 0, 0, 0}, {255, 255, 255, 255, 'x', 0, 'y'}} {
		if hasMark(afterArguments(b), "own.") {
			t.Errorf("%q", b)
		}
	}
}

func TestStaysForItsParent(t *testing.T) {
	if os.Getenv("MARKED") == "yes" {
		_, _ = io.Copy(io.Discard, os.Stdin)
	}
}

// Whatever was seen before, a child that the program left is found once the
// program has ended: its group is still its own.
func TestWhatTheProgramLeftIsFoundAfterItsEnd(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", `sleep 600 >/dev/null & echo $!; exit 3`)
	cmd.SysProcAttr = childAttr()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	f := newFamily(cmd.Process.Pid, "")
	for !f.ended {
		if code, ended := f.reap(); ended && code != 3 {
			t.Errorf("exit code %d", code)
		}
	}
	f.seen = map[process]bool{}
	if f.look(); !f.left() || !slices.ContainsFunc(f.here, func(p process) bool { return p.pid == child }) {
		t.Errorf("found %+v, not %d", f.here, child)
	}
	for range 1000 {
		if !f.left() {
			break
		}
		f.kill()
	}
	if f.left() || alive(child) {
		_ = syscall.Kill(child, syscall.SIGKILL)
		t.Error("it still runs")
	}
	_ = cmd.Wait()
}
