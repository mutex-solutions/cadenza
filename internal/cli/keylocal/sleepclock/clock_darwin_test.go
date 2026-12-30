package sleepclock_test

import (
	"os"
	"os/exec"
	"testing"
)

// The sandboxes of agents don't let a program read when the computer started.
func TestAwakeCanBeReadInASandbox(t *testing.T) {
	const rules = `(version 1)(allow default)(deny sysctl-read (sysctl-name "kern.boottime"))`
	cmd := exec.CommandContext(t.Context(), "/usr/bin/sandbox-exec", "-p", rules, os.Args[0], "-test.run=^TestAwakeCanBeRead$") //nolint:gosec // this test program itself
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}
