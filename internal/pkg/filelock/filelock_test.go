package filelock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const helperEnv = "CADENZA_TEST_LOCK_AND_DIE"

// TestMain also runs as the process that dies with the lock in its hands.
func TestMain(m *testing.M) {
	if path := os.Getenv(helperEnv); path != "" {
		if _, err := Try(path); err != nil {
			os.Exit(1)
		}
		os.Exit(3)
	}
	os.Exit(m.Run())
}

// One holder at a time, however long it takes; closing lets the next one in.
func TestOneHolderAtATime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	held, err := Try(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := Try(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("a second holder: %v", err)
	}
	held.Close()
	next, err := Try(path)
	if err != nil {
		t.Fatalf("after the first let go: %v", err)
	}
	next.Close()
}

// A process that ends without letting go leaves no lock behind.
func TestADeadHoldersLockIsFree(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	cmd := exec.Command(os.Args[0]) //nolint:gosec // this test binary itself
	cmd.Env = append(os.Environ(), helperEnv+"="+path)
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("the holder: %v", err)
	}
	f, err := Try(path)
	if err != nil {
		t.Fatalf("after its holder died: %v", err)
	}
	f.Close()
}
