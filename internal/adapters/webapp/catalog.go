package webapp

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// The embedded build keeps only the compressed copies of a compressible file
// (`make web` prunes the original, which saves about 12 MB of binary):
// app.js.br and app.js.gz, no app.js. Files that weren't compressed stay as
// they are. The catalog, built once at startup, says what each path has.

// entry is one servable path of the build.
type entry struct {
	raw    bool   // the file itself is embedded
	br, gz bool   // compressed copies are embedded
	size   int64  // the uncompressed length
	tag    string // content hash for an ETag; only files revalidated with no-cache have one
}

// hasCopy reports whether the entry has a compressed copy of encoding e.
func (e *entry) hasCopy(enc encoding) bool {
	if enc == brotliCopy {
		return e.br
	}
	return e.gz
}

// etag is the entity tag of one representation: the encodings are different
// bytes, so each gets its own tag.
func (e *entry) etag(enc string) string {
	if e.tag == "" {
		return ""
	}
	if enc == "" {
		return `"` + e.tag + `"`
	}
	return `"` + e.tag + "-" + enc + `"`
}

// revalidated reports whether a path is served with no-cache (so it gets an
// ETag); hashed assets are immutable instead.
func revalidated(p string) bool { return !strings.HasPrefix(p, assetsDir+"/") }

// assetsDir holds the build's hashed assets, the only immutable files.
const assetsDir = "assets"

// buildCatalog lists every servable path of files. A path is servable when
// the file or its gzip copy is embedded: gzip is what plain clients are
// served from when the file itself was pruned.
func buildCatalog(files fs.FS) (map[string]*entry, error) {
	out := map[string]*entry{}
	get := func(p string) *entry {
		if out[p] == nil {
			out[p] = &entry{}
		}
		return out[p]
	}
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if path.Base(p) == ".gitkeep" {
			return nil
		}
		if base, ok := compressedBase(p); ok {
			if strings.HasSuffix(p, brotliCopy.ext) {
				get(base).br = true
			} else {
				get(base).gz = true
			}
			return nil
		}
		if strings.HasSuffix(p, brotliCopy.ext) || strings.HasSuffix(p, gzipCopy.ext) {
			return nil // a real .gz/.br file, not a compressed copy the build wrote
		}
		get(p).raw = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	for p, e := range out {
		if !e.raw && !e.gz {
			delete(out, p) // a lone .br copy: nothing to serve plain clients
			continue
		}
		if err := e.measure(files, p); err != nil {
			return nil, fmt.Errorf("web app file %s: %w", p, err)
		}
	}
	return out, nil
}

// compressedBase returns the source path of a compressed copy the build
// writes next to a file it compresses. A real .gz or .br file elsewhere in
// the build (a pre-compressed download, say) is not a copy of its stem and
// is rejected.
func compressedBase(p string) (string, bool) {
	for _, enc := range encodings {
		if base, ok := strings.CutSuffix(p, enc.ext); ok {
			return base, compressible(base)
		}
	}
	return "", false
}

// compressible reports whether the web build compresses this file type
// (client/tools/bundle-size/src/compress.ts). Files of other types keep their
// original names and are never compressed copies.
func compressible(p string) bool {
	switch path.Ext(p) {
	case ".js", ".mjs", ".css", ".svg", ".json", ".webmanifest":
		return true
	default:
		return false
	}
}

// measure fills in the uncompressed size and, for revalidated files, the
// content hash (of the file, or of its gzip copy when the file was pruned).
// A pruned file's gzip copy is verified once at startup: a damaged build
// fails here instead of serving a truncated reply cached for a year.
func (e *entry) measure(files fs.FS, p string) error {
	source := p
	if !e.raw {
		source = p + gzipCopy.ext
	}
	f, err := files.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	e.size = st.Size()
	if !e.raw {
		if e.size, err = gzipSize(f, st.Size()); err != nil {
			return err
		}
		if err := verifyGzip(f, e.size); err != nil {
			return err
		}
	}
	if revalidated(p) {
		h := sha256.New()
		if err := rewind(f); err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		e.tag = hex.EncodeToString(h.Sum(nil)[:12])
	}
	return nil
}

// verifyGzip inflates a pruned file's gzip copy once, checking its header,
// checksum and that the inflated length matches ISIZE.
func verifyGzip(f fs.File, isize int64) error {
	if err := rewind(f); err != nil {
		return err
	}
	zr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("gzip copy unreadable: %w", err)
	}
	// One byte past the announced length both bounds the inflate and makes
	// the reader consume the trailer, checking the checksum.
	n, copyErr := io.CopyN(io.Discard, zr, isize+1)
	closeErr := zr.Close()
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		return fmt.Errorf("gzip copy unreadable: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("gzip copy unreadable: %w", closeErr)
	}
	if n != isize {
		return fmt.Errorf("gzip copy inflates to %d bytes, trailer says %d", n, isize)
	}
	return nil
}

// gzipSize reads the uncompressed length from a gzip file's trailer (ISIZE,
// the length mod 2^32: exact for the single-member files the build writes,
// all far below 4 GB).
func gzipSize(f fs.File, length int64) (int64, error) {
	rs, ok := f.(io.ReadSeeker)
	if !ok || length < 18 {
		return 0, fmt.Errorf("gzip copy unreadable (%d bytes)", length)
	}
	if _, err := rs.Seek(-4, io.SeekEnd); err != nil {
		return 0, err
	}
	var trailer [4]byte
	if _, err := io.ReadFull(rs, trailer[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint32(trailer[:])), nil
}

// rewind moves f back to its start for a second read.
func rewind(f fs.File) error {
	rs, ok := f.(io.Seeker)
	if !ok {
		return fmt.Errorf("file can't be read twice")
	}
	_, err := rs.Seek(0, io.SeekStart)
	return err
}
