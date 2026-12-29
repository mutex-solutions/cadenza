package selfupdate

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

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
