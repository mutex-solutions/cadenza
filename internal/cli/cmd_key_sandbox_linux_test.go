package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/caller"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/sleepclock"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func init() {
	asAnAgent = func() { _ = unix.Prctl(unix.PR_SET_DUMPABLE, 1, 0, 0, 0) }
}

// shutIn shuts this copy in as its environment says, and starts it anew.
func shutIn() {
	const name = "CADENZA_TEST_KEY_SHUT"
	how := os.Getenv(name)
	if how == "" {
		return
	}
	runtime.LockOSThread()
	ok := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) == nil
	switch how {
	case "landlock": // no new sockets as files, which nothing here makes
		rules := unix.LandlockRulesetAttr{Handled_access_fs: unix.LANDLOCK_ACCESS_FS_MAKE_SOCK}
		fd, _, e := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&rules)), 8, 0)
		if e == unix.ENOSYS || e == unix.EOPNOTSUPP {
			os.Exit(98)
		}
		_, _, e2 := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0)
		ok = ok && e == 0 && e2 == 0
	case "no unix": // no sockets as files, though a pair of them
		filter := []unix.SockFilter{
			{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS}, // the number of the call
			{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: unix.SYS_SOCKET, Jf: 3},
			{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 16}, // its first argument
			{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: unix.AF_UNIX, Jf: 1},
			{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)},
			{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW},
		}
		prog := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]} //nolint:gosec // six
		ok = ok && unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&prog)), 0, 0) == nil
	case "seccomp": // a filter that lets everything through
		all := unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW}
		prog := unix.SockFprog{Len: 1, Filter: &all}
		ok = ok && unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&prog)), 0, 0) == nil
	}
	if !ok {
		os.Exit(99)
	}
	env := slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, name+"=") })
	_ = syscall.Exec("/proc/self/exe", os.Args, env) //nolint:gosec // this test program itself
	os.Exit(99)
}

// bwrap skips where its sandboxes aren't allowed.
func bwrap(t *testing.T, args ...string) []string {
	t.Helper()
	path, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bwrap isn't here")
	}
	line := append([]string{path}, args...)
	if out, err := exec.CommandContext(t.Context(), path, append(slices.Clone(args), "/bin/true")...).CombinedOutput(); err != nil {
		t.Skipf("bwrap can't work here: %s", out)
	}
	return line
}

func askForATime(t *testing.T) (*keyFixture, keyRunner) {
	t.Helper()
	f, run, _ := newKeyRunner(t)
	f.duration = 900
	run(0, "ask", "TOKEN", "--for", "15m", "--why", "read", "--", "/bin/true")
	return f, run
}

func (f *keyFixture) started() int { f.Lock(); defer f.Unlock(); return len(f.starts) }

// A command runs where the helper lives. A caller that lives elsewhere, or
// under stricter rules, is refused and hears what to do.
func TestKeyRunRefusesACallerThatIsMoreShutIn(t *testing.T) {
	for name, c := range map[string]struct {
		wrap func(t *testing.T) []string
		shut string
	}{
		"bwrap":             {wrap: func(t *testing.T) []string { return bwrap(t, "--ro-bind", "/", "/") }},
		"its own processes": {wrap: func(t *testing.T) []string { return bwrap(t, "--dev-bind", "/", "/", "--unshare-pid") }},
		"landlock":          {shut: "landlock"},
		"seccomp":           {shut: "seccomp"},
		"no new rights":     {shut: "mark"},
	} {
		t.Run(name, func(t *testing.T) {
			if c.shut == "landlock" || c.shut == "mark" {
				if mark, err := unix.PrctlRetInt(unix.PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0); err == nil && mark == 1 {
					t.Skip("the asking process already has no new privileges; a second mark in its own tree is indistinguishable")
				}
			}
			f, run := askForATime(t)
			outside := filepath.Join(t.TempDir(), "outside")
			write := []string{"run", "TOKEN", "--", "/bin/sh", "-c", `: > "$0"`, outside}
			if c.wrap != nil {
				f.wrap = c.wrap(t)
			}
			if c.shut != "" {
				f.env = []string{"CADENZA_TEST_KEY_SHUT=" + c.shut}
			}
			got := run(3, write...)
			if !strings.Contains(got, "no key: sandbox") || !strings.Contains(got, "ask for the key inside the sandbox") {
				t.Errorf("%q", got)
			}
			if _, err := os.Stat(outside); err == nil || f.started() != 1 {
				t.Errorf("the command ran: %v, %d starts", err, f.started())
			}
			f.wrap, f.env = nil, nil
			run(0, write...) // the helper goes on for a caller like itself
			if _, err := os.Stat(outside); err != nil || f.started() != 2 {
				t.Errorf("the command didn't run outside: %v, %d starts", err, f.started())
			}
		})
	}
}

// A sandbox may forbid the sockets that later commands need. One use needs none,
// and for a time the agent hears so before anybody is asked.
func TestKeyWhereSocketsAreForbidden(t *testing.T) {
	t.Run("with a helper outside", func(t *testing.T) {
		f, run := askForATime(t)
		f.env = []string{"CADENZA_TEST_KEY_SHUT=no unix"}
		if got := run(3, "run", "TOKEN", "--", "/bin/true"); !strings.Contains(got, "no key: sandbox") {
			t.Errorf("a later command: %q", got)
		}
		if got := run(3, "use", "TOKEN", "--why", "read", "--", "/bin/true"); !strings.Contains(got, "busy") {
			t.Errorf("a name that is taken: %q", got)
		}
	})
	t.Run("alone", func(t *testing.T) {
		f, run, _ := newKeyRunner(t)
		f.env = []string{"CADENZA_TEST_KEY_SHUT=no unix"}
		run(7, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", "exit 7")
		f.Lock()
		f.plan = w.Request{}
		f.Unlock()
		got := run(3, "ask", "OTHER", "--for", "15m", "--why", "read", "--", "/bin/true")
		f.Lock()
		defer f.Unlock()
		if f.plan.ID != "" || !strings.Contains(got, "can't take later commands here") {
			t.Errorf("asked %q, %q", f.plan.ID, got)
		}
	})
}

// What stood above ask is let go of where nobody needs it.
func TestKeyForOnceHoldsNoProgramAbove(t *testing.T) {
	asAnAgent()
	h, _ := testKeeper(t)
	h.clock = &keySleep{since: sleepclock.Unreadable} // so that it ends before asking
	above := caller.Look()
	if len(above.Files()) == 0 {
		t.Skip("nothing above this test")
	}
	sender, _ := testKeySocket(t)
	h.keep(t.Context(), keyArgs{Op: "use", Above: above, Plan: w.Request{Method: w.Env}}, sender)
	for _, f := range above.Files() {
		if f.Close() == nil {
			t.Error("still held")
		}
	}
}

// Asked for by an agent inside a sandbox, the helper lives there and runs what
// is in it. timeout stands for the agent: a program that isn't a shell.
func TestKeyRunInsideTheSandboxItWasAskedIn(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.duration = 900
	key := `key() { "$0" -test.run='^TestKeyCallerProcess$' -- key "$@"; }; `
	inside := key + `key ask TOKEN --for 15m --why read -- /bin/true && key run TOKEN -- /bin/sh -c 'exit 7'`
	f.wrap = append(bwrap(t, "--dev-bind", "/", "/"), "timeout", "60", "/bin/sh", "-c", inside)
	run(7, "ignored")
}

// Where the helper sees nothing but a shell above ask, nobody can say later whose
// command it is: that is refused before the person is asked. use needs no more.
func TestKeyAskWithOnlyAShellAboveIsNotAsked(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.duration = 900
	key := `key() { "$0" -test.run='^TestKeyCallerProcess$' -- key "$@"; }; `
	inside := func(command string) []string {
		return append(bwrap(t, "--dev-bind", "/", "/", "--unshare-pid", "--proc", "/proc", "--as-pid-1"), "/bin/sh", "-c", `(`+key+command+`); exit $?`)
	}
	f.wrap = inside(`key ask TOKEN --for 15m --why read -- /bin/true`)
	got := run(3, "ignored")
	f.Lock()
	if f.plan.ID != "" || !strings.Contains(got, "no key: sandbox.") || !strings.Contains(got, "use cadenza key use") {
		t.Errorf("asked %q, %q", f.plan.ID, got)
	}
	f.duration = 0
	f.Unlock()
	f.wrap = inside(`key use TOKEN --why read -- /bin/sh -c 'exit 7'`)
	run(7, "ignored")
}

// A folder that can't be written shows before the person is asked, and isn't
// taken for a name that is busy.
func TestKeyChecksItsFolderBeforeAsking(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	f.duration = 900
	ask := []string{"ask", "TOKEN", "--for", "15m", "--why", "read", "--", "/bin/true"}
	refused := func(name, got string, says ...string) {
		t.Helper()
		f.Lock()
		defer f.Unlock()
		for _, part := range says {
			if !strings.Contains(got, part) {
				t.Errorf("%s: %q, without %q", name, got, part)
			}
		}
		if f.plan.ID != "" {
			t.Errorf("%s: somebody was asked", name)
		}
	}
	f.wrap = bwrap(t, "--dev-bind", "/", "/", "--ro-bind", dir, dir)
	refused("a folder to read only", run(3, ask...), "no key: folder.", dir, "outside")
	refused("the same, once", run(3, "use", "TOKEN", "--why", "read", "--", "/bin/true"), "no key: folder.", dir)
}

// Each command of some agents gets the same rules anew. The helper asked for in
// one of them runs what comes from the next.
func TestKeyRunFromTheSameRulesAsItWasAskedUnder(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.duration = 900
	f.env = []string{"CADENZA_TEST_KEY_SHUT=seccomp"}
	run(0, "ask", "TOKEN", "--for", "15m", "--why", "read", "--", "/bin/true")
	run(7, "run", "TOKEN", "--", "/bin/sh", "-c", "exit 7")
}

// The command has the umask and the limits of its own caller, not of the one
// that asked for the key, and no file of the helper.
func TestKeyRunTakesItsCallersUmaskAndLimits(t *testing.T) {
	f, run := askForATime(t)
	see := []string{"run", "TOKEN", "--", "/bin/sh", "-c", `echo "$(umask) $(ulimit -n) $(ulimit -Hn) $(ulimit -f) $1"; for fd in 3 4 5 6 7 8 9; do if (true >&"$fd") 2>/dev/null; then echo "file $fd"; fi; done; exit 7`, "sh", "a b"}
	last := func(out string) string { // the command's own, before what is said after a failure
		out, _, _ = strings.Cut(out, "\nIt ran without ")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return lines[len(lines)-1]
	}
	plain := last(run(7, see...))
	f.wrap = []string{"/bin/sh", "-c", `umask 027; ulimit -n 200; ulimit -f 4096; exec "$0" "$@"`}
	if got := last(run(7, see...)); got != "0027 200 200 4096 a b" {
		t.Errorf("a stricter caller: %q", got)
	}
	broken := filepath.Join(t.TempDir(), "broken")
	must(t, os.WriteFile(broken, []byte("\x7fELF"), 0o700)) //nolint:gosec // it has to look like a program
	run(3, "run", "TOKEN", "--", broken)
	f.Lock()
	if got := f.reports[len(f.reports)-1]; got != "did_not_run" {
		t.Errorf("a program that can't start: %q", got)
	}
	f.Unlock()
	f.wrap = nil
	if got := last(run(7, see...)); got != plain {
		t.Errorf("afterwards %q, before %q", got, plain)
	}
}
