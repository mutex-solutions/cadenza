//go:build linux || darwin

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/sleepclock"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// How long the tests' helpers live, and the clock they measure a key's time with.

// endWithTest ends this helper once the folder of its test is gone. By itself
// it would go on for minutes, to tell a server that has ended how its key did.
func endWithTest(dir string) {
	for {
		if _, err := os.Stat(filepath.Join(dir, "certificate")); errors.Is(err, os.ErrNotExist) { //nolint:gosec // the test's own folder
			os.Exit(0)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// movedClock is an hour later as soon as there is a file with its name.
type movedClock struct {
	keylocal.Clock
	file string
}

func (c movedClock) Awake() time.Duration {
	if _, err := os.Stat(c.file); err != nil {
		return c.Clock.Awake()
	}
	return c.Clock.Awake() + time.Hour
}

// moveKeyClock has this process measure a key's time with a movedClock.
func moveKeyClock(file string) {
	keyClock = func() keylocal.Clock { return movedClock{sleepclock.NewClock(), file} }
}

// moveClock moves the helper's clock, if the test asked for that, once the
// server hears that a command runs.
func (f *keyFixture) moveClock(s w.Statement) {
	if s.Result != w.Running || f.later == "" {
		return
	}
	if err := os.WriteFile(f.later, nil, 0o600); err != nil {
		f.t.Error(err)
	}
}

// The end of the time ends a command that still runs, as Stop does. The time is
// over as soon as the server has heard that the command runs.
func TestKeyTimeOverEndsTheRunningProgram(t *testing.T) {
	in, writer, err := os.Pipe()
	must(t, err)
	defer writer.Close()
	defer in.Close()
	f, run, dir := keyRunnerWithInput(t, in)
	f.Lock()
	f.duration = w.QuarterHour
	f.later = filepath.Join(dir, "later")
	f.env = []string{"CADENZA_TEST_KEY_LATER=" + f.later}
	f.Unlock()
	run(137, "ask", "JOB", "--for", "15m", "--why", "read", "--input", "--", "/bin/sh", "-c", "read line")
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.reports, []string{w.Running, w.Failed}) || f.receipts[1].Status != 137 || f.receipts[1].Reason != w.Expired {
		t.Errorf("reports after the time was over: %v", f.receipts)
	}
}

// A test's helpers end with it, whatever they still had to say.
func TestKeyHelpersEndWithTheirTest(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("looks for them in /proc")
	}
	var server string
	helpers := func() (n int) {
		files, err := filepath.Glob("/proc/[0-9]*/cmdline")
		must(t, err)
		for _, file := range files {
			line, _ := os.ReadFile(file) // it may have ended meanwhile
			if strings.Contains(string(line), "\x00"+server+"\x00--keeper") {
				n++
			}
		}
		return n
	}
	t.Run("a test", func(t *testing.T) {
		f, run, _ := newKeyRunner(t)
		f.Lock()
		f.duration = w.QuarterHour
		f.Unlock()
		run(0, "ask", "JOB", "--for", "15m", "--why", "read", "--", emptyProgram)
		f.Lock()
		server = f.plan.Server
		f.Unlock()
		if n := helpers(); n != 1 {
			t.Fatalf("%d helpers of %s, want 1", n, server)
		}
	})
	for range 1500 {
		if helpers() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("its helper still runs")
}
