//go:build linux || darwin

package memory

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestCallerRestoresCoreLimit(t *testing.T) {
	if os.Getenv("CADENZA_TEST_CALLER_LIMIT") != "yes" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCallerRestoresCoreLimit$") //nolint:gosec // isolated copy of this test
		cmd.Env = []string{"CADENZA_TEST_CALLER_LIMIT=yes", "GORACE=atexit_sleep_ms=0"}
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, b)
		}
		return
	}
	read := func() syscall.Rlimit {
		var r syscall.Rlimit
		if e := syscall.Getrlimit(syscall.RLIMIT_CORE, &r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	before := read()
	before.Cur = min(before.Max, 4096)
	if e := syscall.Setrlimit(syscall.RLIMIT_CORE, &before); e != nil {
		t.Fatal(e)
	}
	restore, e := ProtectCaller()
	if e != nil {
		t.Fatal(e)
	}
	if r := read(); r.Cur != 0 || r.Max != before.Max {
		t.Error("wrong protected limit")
	}
	if restore() != nil || read() != before {
		t.Error("original core limit not restored")
	}
}
