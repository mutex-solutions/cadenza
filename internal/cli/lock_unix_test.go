//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
)

func TestConfigLockUnwritableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	dir := filepath.Join(t.TempDir(), "config folder")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockConfig(dir)
	if err == nil {
		unlock()
		t.Fatal("created a lock in a read-only folder")
	}
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "can't write to "+dir) ||
		!strings.Contains(err.Error(), "sandbox may") || strings.Contains(err.Error(), "busy") {
		t.Fatalf("unwritable folder: %v", err)
	}
}

func TestConfigLockBusy(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	synctest.Test(t, func(t *testing.T) {
		second, err := lockConfig(dir)
		if err == nil {
			second()
			t.Fatal("acquired the same lock twice")
		}
		if err.Error() != "the config directory is busy: another cadenza is updating it (fix: try again)" {
			t.Fatalf("held lock: %v", err)
		}
	})
}
