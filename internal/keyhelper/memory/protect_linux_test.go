package memory

import (
	"errors"
	"os"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func TestProtectRefusesWhenCoreExclusionFails(t *testing.T) {
	page, err := unix.Mmap(-1, 0, os.Getpagesize(), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := unix.Munmap(page); err != nil {
			t.Error(err)
		}
	}()
	// madvise requires a page boundary; Linux mlock rounds down.
	if err := protect(page[1:]); !errors.Is(err, unix.EINVAL) {
		t.Errorf("protect on an unaligned address: got %v, want EINVAL", err)
	}
}

func TestAnErrorOfTheProcessMarkIsKept(t *testing.T) {
	if err := setDumpable(3); !errors.Is(err, unix.EINVAL) { // the system knows 0 and 1
		t.Errorf("a mark the system refuses: got %v, want EINVAL", err)
	}
}

// Only the address of a wiped secret stays taken: shut, not locked, and with
// no memory behind it.
func TestAWipedSecretKeepsNoMemory(t *testing.T) {
	s := room(t, 8)
	b := s.Bytes()
	at := uintptr(unsafe.Pointer(unsafe.SliceData(b)))
	b[0] = 1
	s.Wipe()
	all, err := smaps("self")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(m mapping) bool { return m.from <= at && at < m.to })
	if i < 0 {
		t.Fatal("the address is free for the next secret")
	}
	if m := all[i]; m.mode != "---p" || m.has("lo") || m.rss != 0 {
		t.Errorf("mode %s, flags %v, %d kB in memory; want it shut, not locked and empty", m.mode, m.flags, m.rss)
	}
}
