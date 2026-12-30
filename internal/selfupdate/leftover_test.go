package selfupdate

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

// TestInstallThatHangs is no test: TestALeftoverOfAKilledUpgradeGoes runs it
// as an upgrade in a process of its own, which it can kill.
func TestInstallThatHangs(t *testing.T) {
	if os.Getenv("CADENZA_TEST_HANGING_INSTALL") != "1" {
		t.Skip("run by TestALeftoverOfAKilledUpgradeGoes")
	}
	_ = Install(context.Background(), "cadenza", []byte("cadenza 0.2.0"), "0.2.0", func(context.Context, string) (string, error) {
		fmt.Println("the new binary is written")
		select {}
	})
}

func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// The new binary of an upgrade that runs stays, also when that upgrade was
// paused for long. Once it is killed, the next look removes it, without waiting.
func TestALeftoverOfAKilledUpgradeGoes(t *testing.T) {
	exe := installed(t, "cadenza 0.1.8")
	dir := filepath.Dir(exe)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), self, "-test.run=^TestInstallThatHangs$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CADENZA_TEST_HANGING_INSTALL=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	RemoveLeftovers(exe)
	if names := namesIn(t, dir); len(names) != 2 {
		t.Errorf("beside a running upgrade: %v", names)
	}
	parts, err := filepath.Glob(filepath.Join(dir, fmt.Sprintf(".cadenza-new-%d-*", cmd.Process.Pid)))
	if err != nil || len(parts) != 1 {
		t.Fatalf("the upgrade's new binary: %v, %v", parts, err)
	}
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(parts[0], old, old); err != nil {
		t.Fatal(err)
	}
	RemoveLeftovers(exe)
	if names := namesIn(t, dir); len(names) != 2 {
		t.Errorf("beside an upgrade that was paused: %v", names)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if names := namesIn(t, dir); len(names) != 2 {
		t.Fatalf("the killed upgrade left nothing, so this shows nothing: %v", names)
	}
	want := []string{"cadenza"}
	if !fixtureBelongsToUser(t, parts[0]) {
		want = append(want, filepath.Base(parts[0]))
		slices.Sort(want)
	}
	RemoveLeftovers(exe)
	if names := namesIn(t, dir); !slices.Equal(names, want) {
		t.Errorf("after a killed upgrade: %v", names)
	}
}

// Files of upgrades before v0.3.24 don't name their process: they go once
// nothing touches them any more. Everything else beside the program stays: the
// file of a process that runs, also the system's own, and every name whose
// numbers are not written as an upgrade writes them.
func TestRemoveLeftoversTakesOnlyWhatAnUpgradeWrote(t *testing.T) {
	exe := installed(t, "cadenza 0.1.8")
	dir := filepath.Dir(exe)
	old := time.Now().Add(-2 * quietTime)
	put := func(name string, age time.Time) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, age, age); err != nil {
			t.Fatal(err)
		}
	}
	system := 1
	if runtime.GOOS == "windows" {
		system = 4 // there is no process 1
	}
	running := fmt.Sprintf(".cadenza-new-%d-1", os.Getpid())
	stay := []string{".cadenza-new-", ".cadenza-new--5", ".cadenza-new-1-2-3", ".cadenza-new-12.bak", ".cadenza-new-notes", ".cadenza-new-x-12",
		".cadenza-new-0012", ".cadenza-new-202612300101", ".cadenza-new-4294967296", ".cadenza-new-00", ".cadenza-new-+5",
		".cadenza-new-2147483647-0012", ".cadenza-new-2147483647-4294967296", ".cadenza-new-02147483647-1", ".cadenza-new-0-1",
		".cadenza-new-2147483648-1", ".cadenza-new-4294967297-1", fmt.Sprintf(".cadenza-new-%d-1", system), running,
		".cadenza-server-new-12", ".my.cadenza-new-12", "cadenza-new-12"}
	for _, name := range stay {
		put(name, old)
	}
	putLeftover := func(name string, age time.Time) {
		t.Helper()
		put(name, age)
		if !fixtureBelongsToUser(t, filepath.Join(dir, name)) {
			stay = append(stay, name)
		}
	}
	putLeftover(".cadenza-new-12", old)
	putLeftover(".cadenza-new-0", old)
	putLeftover(".cadenza-new-4294967295", old)
	putLeftover(".cadenza-new-2147483647-0", time.Now()) // no system gives a process this number
	put(".cadenza-new-34", time.Now())
	if err := os.MkdirAll(filepath.Join(dir, ".cadenza-new-56", "mine"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := append(stay, "cadenza", ".cadenza-new-34", ".cadenza-new-56")
	t.Run("symlink", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(dir, ".cadenza-new-notes"), filepath.Join(dir, ".cadenza-new-78")); err != nil {
			t.Skip("no links here: ", err)
		}
		want = append(want, ".cadenza-new-78")
	})
	RemoveLeftovers(exe)
	slices.Sort(want)
	if got := namesIn(t, dir); !slices.Equal(got, want) {
		t.Errorf("left %q\nwant %q", got, want)
	}
}
