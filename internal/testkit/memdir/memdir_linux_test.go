package memdir

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder in memory that only somebody else may write to is passed over: the
// tests take the ordinary temporary folder then instead of not starting.
func TestAFolderOneMayNotWriteToIsNotTaken(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "closed")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 && usable(dir) {
		t.Error("a folder without the right to write is taken")
	}
	if usable(filepath.Join(dir, "none")) {
		t.Error("a folder that isn't there is taken")
	}
}
