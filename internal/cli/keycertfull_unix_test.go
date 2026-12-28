//go:build unix

package cli

import (
	"os"
	"syscall"
	"testing"
)

// The folder is made, but the file in it can't be written.
func TestFailedCertificateFileLeavesNoFolder(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes everywhere")
	}
	issuer := exampleIssuer(t)
	left, a := certFolder(t), certApp(t)
	if _, err := a.keyFolder(); err != nil {
		t.Fatal(err)
	}
	old := syscall.Umask(0o200) // the new folder takes no file
	file, remove, err := a.keyCertFile(issuer)
	syscall.Umask(old)
	if !isUnavailable(err) || file != "" || remove != nil {
		t.Errorf("%q, %v", file, err)
	}
	if n := left(); n != 0 {
		t.Errorf("%d folders are left", n)
	}
}
