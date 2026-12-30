package launch

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// While a program runs and after it ended, its value lies in the memory it is
// kept in and nowhere else in this process.
func TestNoCopyOfAValueStays(t *testing.T) {
	page, err := unix.Mmap(-1, 0, os.Getpagesize(), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Munmap(page) }()
	// Made in place, so that the test has no copy of it either.
	value := page[:32]
	for i := range value {
		value[i] = byte('A' + (i*7+int(time.Now().UnixNano()>>(i%20)))%26)
	}
	for _, method := range []string{keywire.Env, keywire.Stdin} {
		script := map[string]string{keywire.Env: `printf '%s\n' "$TOKEN"; read x <"$1"`, keywire.Stdin: `read k; echo "$k"; read x <"$1"`}[method]
		wait := filepath.Join(t.TempDir(), "wait")
		if err := unix.Mkfifo(wait, 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		during := 0
		a := Action{
			Plan:   keywire.Request{Method: method, Fields: []keywire.Field{{Name: "TOKEN"}}, Program: "/bin/sh", Argv: []string{"sh", "-c", script, "sh", wait}, Folder: "/"},
			Values: [][]byte{value}, In: nil, Out: &out, Err: io.Discard, Ready: func() bool { return true },
			Running: func() {
				during = copies(t, value)
				if hold, err := os.OpenFile(wait, os.O_WRONLY, 0); err == nil {
					_ = hold.Close()
				}
			},
		}
		a.Run()
		if out.String() != strings.Repeat(".", len(value))+"\n" {
			t.Fatalf("%s: the program didn't get it: %d bytes", method, out.Len())
		}
		if after := copies(t, value); during != 1 || after != 1 {
			t.Errorf("%s: %d copies while it ran, %d after", method, during, after)
		}
	}
}

// copies counts where value lies in this process.
func copies(t *testing.T, value []byte) int {
	t.Helper()
	maps, err := os.Open("/proc/self/maps")
	if err != nil {
		t.Fatal(err)
	}
	defer maps.Close()
	mem, err := os.Open("/proc/self/mem")
	if err != nil {
		t.Fatal(err)
	}
	defer mem.Close()
	// What is read here isn't counted: it lies in pages of its own.
	const size = 1 << 20
	buf, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Munmap(buf) }()
	own := addressOf(buf)
	found := 0
	for lines := bufio.NewScanner(maps); lines.Scan(); {
		var from, to uint64
		var may string
		if _, err := fmt.Sscanf(lines.Text(), "%x-%x %s", &from, &to, &may); err != nil || !strings.HasPrefix(may, "rw") {
			continue
		}
		for at := from; at < to; {
			if at >= own && at < own+size {
				at = own + size
				continue
			}
			end := min(to, at+size)
			if at < own {
				end = min(end, own)
			}
			n, _ := mem.ReadAt(buf[:end-at], int64(at))
			if n < len(value) {
				break
			}
			found += bytes.Count(buf[:n], value)
			if end == to || end == own {
				at = end
			} else {
				at = end - uint64(len(value)) + 1 // one may lie across two reads
			}
		}
	}
	return found
}

func addressOf(b []byte) uint64 { return uint64(uintptr(unsafe.Pointer(unsafe.SliceData(b)))) }
