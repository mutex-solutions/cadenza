//go:build unix

package diskfull

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestIsTellsAFullDisk(t *testing.T) {
	full := &os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}
	if !Is(full) || Is(&os.PathError{Op: "write", Path: "x", Err: syscall.EACCES}) || Is(errors.New("no space left on device")) || Is(nil) {
		t.Fatal("a full disk isn't told apart")
	}
}

func TestUnder(t *testing.T) {
	dir := t.TempDir()
	if Under(dir, 0) || !Under(dir, math.MaxUint64) {
		t.Fatal("the room left isn't compared")
	}
	if Under(filepath.Join(dir, "gone"), math.MaxUint64) {
		t.Fatal("a folder that isn't there counts as full")
	}
}
