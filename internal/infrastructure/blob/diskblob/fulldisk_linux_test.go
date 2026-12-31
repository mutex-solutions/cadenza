//go:build linux

package diskblob

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// fullDisk is an upload during which the disk runs full: before its first
// bytes it puts /dev/full, which takes no byte, in the place of the file the
// store writes them to.
type fullDisk struct {
	t    *testing.T
	tmp  string
	data *bytes.Reader
}

func (f *fullDisk) Read(p []byte) (int, error) {
	open, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		f.t.Fatal(err)
	}
	for _, e := range open {
		at, _ := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
		if !strings.HasPrefix(at, filepath.Join(f.tmp, "put-")) {
			continue
		}
		fd, err := strconv.Atoi(e.Name())
		if err != nil {
			f.t.Fatal(err)
		}
		full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
		if err != nil {
			f.t.Skip("no /dev/full here")
		}
		defer full.Close()
		if err := syscall.Dup3(int(full.Fd()), fd, 0); err != nil {
			f.t.Fatal(err)
		}
	}
	return f.data.Read(p)
}

// A file that couldn't be written is the server's failure: the answer says that
// its disk is full and doesn't blame the client's connection.
func TestAFullDiskIsNotTakenForASlowConnection(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Dir: dir, BaseURL: "http://x", Secret: testSecret})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("a file for a disk without room")
	body := &fullDisk{t: t, tmp: filepath.Join(dir, "tmp"), data: bytes.NewReader(data)}
	status, answer := s.store(t.Context(), body, shaHex(data), int64(len(data)), "u_1")
	if status != http.StatusInsufficientStorage || answer != "The server's disk is full." {
		t.Fatalf("stored with %d %q", status, answer)
	}
}
