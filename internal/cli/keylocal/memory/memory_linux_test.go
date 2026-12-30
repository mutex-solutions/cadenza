package memory

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// childEnv makes the test program play a helper that holds a secret.
const childEnv = "CADENZA_TEST_MEMORY_CHILD"

func TestMain(m *testing.M) {
	if role := os.Getenv(childEnv); role != "" {
		if err := child(role); err != nil {
			fmt.Println("failed:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// child does what role names, says "ready" and what it sees of itself, and
// waits until its input is closed.
func child(role string) error {
	if role == "nolock" {
		if err := unix.Setrlimit(unix.RLIMIT_MEMLOCK, &unix.Rlimit{}); err != nil {
			return err
		}
		before, err := leftOut()
		if err != nil {
			return err
		}
		if s, err := New(32); !errors.Is(err, syscall.ENOMEM) && !errors.Is(err, syscall.EPERM) || s != nil {
			return fmt.Errorf("a secret without locked memory: %w", err)
		}
		after, err := leftOut()
		if err != nil {
			return err
		}
		if after != before {
			return fmt.Errorf("%d bytes were not handed back", after-before)
		}
	} else {
		s, err := New(markerSize)
		if err != nil {
			return err
		}
		defer s.Wipe()
		mark(s.Bytes(), 'S')
		plain := make([]byte, markerSize)
		mark(plain, 'P')
		defer func() { plain[0] = 0 }() // alive until the end
	}
	if role == "hard" {
		if err := Harden(); err != nil {
			return err
		}
	}
	dumpable, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	if err != nil {
		return err
	}
	var core unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &core); err != nil {
		return err
	}
	fmt.Println("ready", dumpable, core.Cur, core.Max)
	_, err = io.Copy(io.Discard, os.Stdin)
	return err
}

const markerSize = 64

// mark writes a marker letter by letter, so that no copy of the whole is
// anywhere else in the process.
func mark(b []byte, kind byte) {
	next := byte(11)
	for i := range b {
		b[i] = kind ^ next
		next += 37
	}
}

func marker(kind byte) []byte {
	b := make([]byte, markerSize)
	mark(b, kind)
	return b
}

// leftOut is how much memory core files leave out. Beside secrets that is only
// what the race detector sets aside once, at the start.
func leftOut() (n uintptr, err error) {
	all, err := smaps("self")
	for _, m := range all {
		if m.has("dd") {
			n += m.to - m.from
		}
	}
	return n, err
}

// startChild gives the child's number and its line after "ready".
func startChild(t *testing.T, role string) (pid int, says string) {
	t.Helper()
	cmd := exec.Command(os.Args[0]) //nolint:gosec // this test program itself
	// The race detector otherwise waits a second at every exit.
	cmd.Env = append(os.Environ(), childEnv+"="+role, "GORACE=atexit_sleep_ms=0")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("the child: %v", err)
		}
	})
	line, err := bufio.NewReader(out).ReadString('\n')
	says, ready := strings.CutPrefix(strings.TrimSpace(line), "ready ")
	if !ready {
		t.Fatalf("the child says %q, %v", line, err)
	}
	return cmd.Process.Pid, says
}

// A system that hands core files to a program ignores the limit, and one that
// writes files itself keeps to it: both must be set.
func TestHardenForbidsCoreFiles(t *testing.T) {
	if _, says := startChild(t, "hard"); says != "0 0 0" {
		t.Errorf("dumpable, core limit now and at most: %s, want 0 0 0", says)
	}
	if _, says := startChild(t, "soft"); !strings.HasPrefix(says, "1 ") {
		t.Errorf("without Harden: %s, want a dumpable process", says)
	}
}

func TestHardenShutsTheMemoryToTheSameUser(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every process")
	}
	pid, _ := startChild(t, "soft")
	f, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		t.Skipf("this system shuts it to everybody: %v", err)
	}
	_ = f.Close()
	pid, _ = startChild(t, "hard")
	if f, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid)); err == nil {
		_ = f.Close()
		t.Error("another program of the user can read the helper's memory")
	}
}

// What a core file would hold is every readable mapping without the kernel's
// "dd" mark. The process is not hardened, so this is the secret's own guard.
func TestSecretIsNotInACoreFile(t *testing.T) {
	pid, _ := startChild(t, "soft")
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		t.Skipf("this system doesn't let a test read its child: %v", err)
	}
	defer func() { _ = mem.Close() }()
	all, err := smaps(strconv.Itoa(pid))
	if err != nil {
		t.Fatal(err)
	}
	var plainDumped, secretDumped, secretLeft bool
	for _, m := range all {
		// The race detector's own maps are far larger than anything of Go's.
		if !strings.HasPrefix(m.mode, "rw") || m.to-m.from > 256<<20 {
			continue
		}
		b := make([]byte, m.to-m.from)
		// A few of the kernel's own can't be read: they stay zero.
		n, _ := mem.ReadAt(b, int64(m.from)) //nolint:gosec // the lower half of the addresses
		secret := bytes.Contains(b[:n], marker('S'))
		if m.has("dd") {
			secretLeft = secretLeft || secret
		} else {
			secretDumped = secretDumped || secret
			plainDumped = plainDumped || bytes.Contains(b[:n], marker('P'))
		}
	}
	if !plainDumped || !secretLeft {
		t.Errorf("the search is no good: ordinary value found %v, secret found in what is left out %v", plainDumped, secretLeft)
	}
	if secretDumped {
		t.Error("the secret would be in a core file")
	}
}

func TestSecretIsLockedAndLeftOut(t *testing.T) {
	b := room(t, 32).Bytes()
	at := uintptr(unsafe.Pointer(&b[0]))
	all, err := smaps("self")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if at < m.from || at >= m.to {
			continue
		}
		if !m.has("lo") {
			t.Errorf("the secret can be swapped to disk: %v", m.flags)
		}
		if !m.has("dd") {
			t.Errorf("the secret would be in a core file: %v", m.flags)
		}
		return
	}
	t.Error("the secret's memory isn't listed")
}

func TestNoSecretWithoutLockedMemory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may lock as much as it likes")
	}
	startChild(t, "nolock")
}

type mapping struct {
	from, to uintptr
	mode     string
	flags    []string
	rss      int // kB in memory
}

func (m mapping) has(flag string) bool {
	return slices.Contains(m.flags, flag)
}

func smaps(pid string) ([]mapping, error) {
	b, err := os.ReadFile("/proc/" + pid + "/smaps")
	if err != nil {
		return nil, err
	}
	var all []mapping
	for line := range strings.Lines(string(b)) {
		var m mapping
		if n, _ := fmt.Sscanf(line, "%x-%x %s", &m.from, &m.to, &m.mode); n == 3 {
			all = append(all, m)
		} else if n, _ := fmt.Sscanf(line, "Rss: %d kB", &m.rss); n == 1 && len(all) > 0 {
			all[len(all)-1].rss = m.rss
		} else if flags, ok := strings.CutPrefix(line, "VmFlags:"); ok && len(all) > 0 {
			all[len(all)-1].flags = strings.Fields(flags)
		}
	}
	return all, nil
}
