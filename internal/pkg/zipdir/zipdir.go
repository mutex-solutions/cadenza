package zipdir

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// ErrTooLarge means the directory is larger, or has more entries, than allowed.
var ErrTooLarge = errors.New("the ZIP directory is too large")

// findingIt is what archive/zip reads at most to find the directory.
const findingIt = 128 << 10

// Open is zip.NewReader for a file with at most maxEntries entries in a
// directory of at most maxBytes (about; it is read in blocks).
func Open(r io.ReaderAt, size, maxBytes int64, maxEntries int) (*zip.Reader, error) {
	b := &budgetReaderAt{ra: r, budget: maxBytes + findingIt, maxEntries: uint64(max(maxEntries, 0))}
	zr, err := zip.NewReader(b, size)
	b.spent = true
	if err != nil {
		return nil, err
	}
	if len(zr.File) > maxEntries {
		return nil, ErrTooLarge
	}
	return zr, nil
}

// budgetReaderAt fails reads once budget bytes or more than maxEntries
// entries in a row have been read, so zip.NewReader, which reads directory
// entries until one is malformed whatever count the archive declares, holds a
// bounded number of them. Reads are free again once the directory is read
// (spent).
type budgetReaderAt struct {
	ra         io.ReaderAt
	budget     int64
	maxEntries uint64
	spent      bool
	next       int64  // where a read goes on from the last one
	tail       []byte // the last bytes before next: an entry's mark can lie across
	entries    uint64
}

// entryMark starts each entry of a ZIP directory.
var entryMark = []byte("PK\x01\x02")

func (b *budgetReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if b.spent {
		return b.ra.ReadAt(p, off)
	}
	if b.budget -= int64(len(p)); b.budget < 0 {
		return 0, ErrTooLarge
	}
	n, err := b.ra.ReadAt(p, off)
	if declaredEntries(p[:n]) > b.maxEntries || b.count(p[:n], off) > b.maxEntries {
		return 0, ErrTooLarge
	}
	return n, err
}

// count is how many entries have been read in one go, up to the end of p.
func (b *budgetReaderAt) count(p []byte, off int64) uint64 {
	if off != b.next {
		b.tail, b.entries = nil, 0
	}
	across := append(b.tail, p[:min(len(p), len(entryMark)-1)]...)
	b.entries += uint64(bytes.Count(across, entryMark) + bytes.Count(p, entryMark)) //nolint:gosec // a count is never negative
	if len(p) >= len(entryMark)-1 {
		across = p
	}
	b.tail = bytes.Clone(across[max(0, len(across)-len(entryMark)+1):])
	b.next = off + int64(len(p))
	return b.entries
}

// declaredEntries is the entry count of the ZIP64 end record p is, or 0.
// zip.NewReader reads that record on its own and then makes room for as many
// entries as it declares, before it reads one. The count of a file without
// the record has 16 bits.
func declaredEntries(p []byte) uint64 {
	const recordLen, countAt = 56, 32
	if len(p) != recordLen || string(p[:4]) != "PK\x06\x06" {
		return 0
	}
	return binary.LittleEndian.Uint64(p[countAt:])
}
