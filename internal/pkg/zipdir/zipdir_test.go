package zipdir

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
)

func zipOf(t *testing.T, entries int, name string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := range entries {
		w, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%s%d", name, i), Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, "body"); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestOpenHoldsADirectoryToItsLimits(t *testing.T) {
	for _, tc := range []struct {
		entries, most int
		name          string
		ok            bool
	}{
		{10, 10, "a", true},
		{11, 10, "a", false},
		{70_000, 70_000, "a", true}, // more than 16 bits count: the file has a ZIP64 record
		{70_000, 69_999, "a", false},
		{100, 1000, strings.Repeat("n", 60_000), false},
	} {
		b := zipOf(t, tc.entries, tc.name)
		z, err := Open(bytes.NewReader(b), int64(len(b)), 5<<20, tc.most)
		if !tc.ok {
			if !errors.Is(err, ErrTooLarge) {
				t.Errorf("%d entries of at most %d: %v", tc.entries, tc.most, err)
			}
			continue
		}
		if err != nil || len(z.File) != tc.entries {
			t.Fatalf("%d entries of at most %d: %v", tc.entries, tc.most, err)
		}
		rc, err := z.File[tc.entries-1].Open()
		if err != nil {
			t.Fatal(err)
		}
		if body, err := io.ReadAll(rc); err != nil || string(body) != "body" {
			t.Errorf("the last entry: %q %v", body, err)
		}
	}
	if _, err := Open(strings.NewReader("no ZIP file"), 11, 1<<20, 10); !errors.Is(err, zip.ErrFormat) {
		t.Errorf("no ZIP file: %v", err)
	}
}

// hollow is a file of size bytes that are all zero but its end.
type hollow struct {
	size int64
	end  []byte
}

func (h hollow) ReadAt(p []byte, off int64) (int, error) {
	clear(p)
	if into := off - (h.size - int64(len(h.end))); into >= 0 {
		return copy(p, h.end[into:]), nil
	} else if int64(len(p)) > -into {
		copy(p[-into:], h.end)
	}
	return len(p), nil
}

// A file's own word on how many entries it has makes no room for them.
func TestOpenDoesNotBelieveTheDeclaredCount(t *testing.T) {
	const size, count = 4 << 30, 2000 << 16
	at := uint64(size - 98)
	le := binary.LittleEndian
	b := append(le.AppendUint64([]byte("PK\x06\x06"), 44), make([]byte, 12)...)
	b = le.AppendUint64(le.AppendUint64(b, count), count)
	b = le.AppendUint64(le.AppendUint64(b, 0), at)
	b = append(b, "PK\x06\x07\x00\x00\x00\x00"...)
	b = append(le.AppendUint64(b, at), 1, 0, 0, 0)
	b = append(b, "PK\x05\x06\x00\x00\x00\x00"...)
	b = append(append(b, bytes.Repeat([]byte{0xff}, 12)...), 0, 0)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := Open(hollow{size, b}, size, 32<<20, 200_000)
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; !errors.Is(err, ErrTooLarge) || used > 1<<20 {
		t.Fatalf("%d declared entries took %d bytes: %v", count, used, err)
	}
}
