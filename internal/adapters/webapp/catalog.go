package webapp

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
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
func revalidated(p string) bool { return !strings.HasPrefix(p, "assets/") }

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
		switch {
		case strings.HasSuffix(p, brotliCopy.ext):
			get(strings.TrimSuffix(p, brotliCopy.ext)).br = true
		case strings.HasSuffix(p, gzipCopy.ext):
			get(strings.TrimSuffix(p, gzipCopy.ext)).gz = true
		default:
			get(p).raw = true
		}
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

// measure fills in the uncompressed size and, for revalidated files, the
// content hash (of the file, or of its gzip copy when the file was pruned).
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
	}
	if revalidated(p) {
		h := sha256.New()
		if _, err := seekStart(f); err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		e.tag = hex.EncodeToString(h.Sum(nil)[:12])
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

// seekStart rewinds f for a second read.
func seekStart(f fs.File) (int64, error) {
	rs, ok := f.(io.Seeker)
	if !ok {
		return 0, fmt.Errorf("file can't be read twice")
	}
	return rs.Seek(0, io.SeekStart)
}
