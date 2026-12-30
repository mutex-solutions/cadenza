package launch

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// Where a sandbox has users of its own, its user 0 may be anybody.
func TestMadeUpOwnersAreNotTheSystem(t *testing.T) {
	const inside = "CADENZA_TEST_OWN_USERS"
	if os.Getenv(inside) != "" {
		if realOwners() {
			t.Error("they count as the system's")
		}
		return
	}
	cmd := exec.CommandContext(t.Context(), "/proc/self/exe", "-test.run=^TestMadeUpOwnersAreNotTheSystem$")
	cmd.Env = append(os.Environ(), inside+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
	}
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Skipf("no users of its own here: %v", err)
	}
	if err != nil {
		t.Errorf("%v: %s", err, out)
	}
}
