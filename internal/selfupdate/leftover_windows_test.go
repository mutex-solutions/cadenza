package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Windows can give a new file to a group. Read the actual fixture's owner
// through its handle, independently of the cleanup code's path lookup.
func fixtureBelongsToUser(t *testing.T, path string) bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if owner == nil || !owner.IsValid() || user.User.Sid == nil || !user.User.Sid.IsValid() {
		t.Fatal("cannot determine the file owner or current user")
	}
	return owner.Equals(user.User.Sid)
}

// Only the account a file belongs to owns it, and in doubt nobody does.
func TestOwnedByComparesTheFilesOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatal(err)
	}
	if !ownedBy(path, owner) {
		t.Error("the file's owner does not own it")
	}
	if ownedBy(path, everyone) {
		t.Error("another account owns the file")
	}
	if ownedBy(path+"-gone", owner) {
		t.Error("somebody owns a file that isn't there")
	}
}

// A process that runs has not ended, whether or not it may be looked at: 4 is
// the system's own.
func TestProcessEndedNeedsToBeSure(t *testing.T) {
	for _, pid := range []int{os.Getpid(), 4} {
		if processEnded(pid) {
			t.Errorf("process %d runs", pid)
		}
	}
}

// Keep a handle open so Windows retains the process object after exit.
func TestProcessEndedWithAnOpenHandle(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), self, "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)) //nolint:gosec // Windows process IDs are DWORDs.
	if err != nil {
		_ = cmd.Wait()
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !processEnded(pid) {
		t.Error("a handle kept an exited process looking live")
	}
}
