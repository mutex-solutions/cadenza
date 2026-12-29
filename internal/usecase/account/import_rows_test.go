package account

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// countedReads counts the bytes read from an upload.
type countedReads struct {
	io.ReaderAt
	n int
}

func (c *countedReads) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.ReaderAt.ReadAt(p, off)
	c.n += n
	return n, err
}

// bareDirectory is a ZIP of only a directory, with n entries of one letter.
func bareDirectory(n int) []byte {
	entry := make([]byte, 47)
	copy(entry, "PK\x01\x02")
	entry[28], entry[46] = 1, 'x' // the name's length, and the name
	b := bytes.Repeat(entry, n)
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	binary.LittleEndian.PutUint16(end[8:], uint16(n))       //nolint:gosec // a ZIP keeps this count modulo 65536
	binary.LittleEndian.PutUint16(end[10:], uint16(n))      //nolint:gosec // a ZIP keeps this count modulo 65536
	binary.LittleEndian.PutUint32(end[12:], uint32(len(b))) //nolint:gosec // 33 MB at most
	return append(b, end...)
}

// Reading the directory of an upload stops at the most entries an export has,
// not at its end.
func TestImportStopsReadingADirectoryWithTooManyEntries(t *testing.T) {
	file := bareDirectory(700_000)
	r := &countedReads{ReaderAt: bytes.NewReader(file)}
	if _, _, err := openExport(r, int64(len(file)), MaxImportBytes); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("700,000 entries: %v", err)
	}
	if most := 47*maxImportEntries + 1<<20; r.n > most {
		t.Fatalf("read %d bytes of the directory, want at most %d", r.n, most)
	}
	file = bareDirectory(maxImportEntries)
	if zr, _, err := openExport(bytes.NewReader(file), int64(len(file)), MaxImportBytes); err != nil || len(zr.File) != maxImportEntries {
		t.Fatalf("as many entries as an export may have: %v", err)
	}
}
