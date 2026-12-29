package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// limits bound the manifest read into memory. The manifest comes last and
// has one entry per file before it, so its bound grows with the files the
// archive really holds: every manifest a backup writes fits, however many
// files the server has, and a hostile one can't be much larger than its archive.
type limits struct {
	manifest int64 // for everything but the entries
	perEntry int64 // more for each file read before the manifest
}

// An entry takes about 210 bytes: a stored file's path and hash have fixed
// lengths, and a table's name has at most 63 bytes.
var defaultLimits = limits{manifest: 64 << 20, perEntry: 512}

const (
	// maxDatabaseFiles is far above the tables a Postgres server has, each of
	// which is one file. Stored files have no such bound.
	maxDatabaseFiles = 1000
	// maxPadding is what may follow the end of the tar: programs that pack one
	// fill up its last block.
	maxPadding = 1 << 20
)

// verify reads the archive in file the way a restore does, without writing
// anything, so that a backup is only called one when it can be restored.
func verify(ctx context.Context, file string, lim limits) error {
	m, err := readArchive(ctx, file, lim, func(name string, r io.Reader) (Entry, error) {
		return hashEntry(io.Discard, name, r)
	})
	if err != nil {
		return err
	}
	return m.checkDatabase()
}

// extract unpacks the archive into work, checking every entry against the
// manifest, and returns the manifest.
func extract(ctx context.Context, file, work string, lim limits) (Manifest, error) {
	return readArchive(ctx, file, lim, func(name string, r io.Reader) (Entry, error) {
		return unpack(r, work, name)
	})
}

// readArchive hands every file in the archive to each and checks what each
// returns against the manifest, which it returns.
func readArchive(ctx context.Context, file string, lim limits, each func(name string, r io.Reader) (Entry, error)) (Manifest, error) {
	f, err := os.Open(file)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(stoppable{ctx, f})
	if err != nil {
		return Manifest{}, fmt.Errorf("%s is not a Cadenza backup: %w", file, err)
	}
	tr := tar.NewReader(gz)
	got := map[string]Entry{}
	var m Manifest
	var sawManifest bool
	databaseFiles := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("read the backup: %w", err)
		}
		switch {
		case h.Name == manifestPath:
			if most := lim.manifest + lim.perEntry*int64(len(got)); h.Size > most {
				return Manifest{}, fmt.Errorf("the manifest has %d bytes, more than the %d that %d files can need: the backup is damaged", h.Size, most, len(got))
			}
			if err := json.NewDecoder(tr).Decode(&m); err != nil {
				return Manifest{}, fmt.Errorf("read the manifest: %w", err)
			}
			sawManifest = true
		case h.Typeflag == tar.TypeReg && allowedPath(h.Name):
			if err := checkEntry(h.Name, got, &databaseFiles); err != nil {
				return Manifest{}, err
			}
			e, err := each(h.Name, tr)
			if err != nil {
				return Manifest{}, err
			}
			got[h.Name] = e
		default:
			return Manifest{}, fmt.Errorf("the backup has an unexpected entry %q", h.Name)
		}
	}
	if err := checkEnd(gz); err != nil {
		return Manifest{}, err
	}
	if !sawManifest {
		return Manifest{}, fmt.Errorf("%s has no manifest: it is not a complete Cadenza backup", file)
	}
	return m, m.check(got)
}

// checkEntry refuses a file before any of it is unpacked: one the archive had
// already, a stored file that isn't where the server keeps it, a database file
// in a folder of its own, and more database files, which it counts, than there
// can be.
func checkEntry(name string, got map[string]Entry, databaseFiles *int) error {
	if _, twice := got[name]; twice {
		return fmt.Errorf("the backup holds %s twice", name)
	}
	if _, ok := storedHash(name); !ok && strings.HasPrefix(name, filesDir) {
		return errWrongName(name)
	}
	if file, ok := strings.CutPrefix(name, databaseDir); ok {
		if strings.Contains(file, "/") {
			return fmt.Errorf("the backup has an unexpected entry %q", name)
		}
		*databaseFiles++
	}
	if *databaseFiles > maxDatabaseFiles {
		return fmt.Errorf("the backup holds more than %d database files: it is damaged or was changed", maxDatabaseFiles)
	}
	return nil
}

// checkEnd reads what follows the tar. It ends before the compressed stream
// does, whose end holds the checksum of everything read, the manifest included.
func checkEnd(gz io.Reader) error {
	_, err := io.CopyN(io.Discard, gz, maxPadding+1)
	if err == nil {
		return errors.New("the backup goes on after its end: it is damaged or was changed")
	}
	if !errors.Is(err, io.EOF) {
		return fmt.Errorf("the end of the backup is damaged or cut off: %w", err)
	}
	return nil
}

// stoppable reads from r until ctx ends.
type stoppable struct {
	ctx context.Context
	r   io.Reader
}

func (s stoppable) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.r.Read(p)
}

func unpack(r io.Reader, work, name string) (Entry, error) {
	p := filepath.Join(work, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return Entry{}, err
	}
	out, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Entry{}, fmt.Errorf("unpack %s: %w", name, err)
	}
	e, err := hashEntry(out, name, r)
	return e, errors.Join(err, out.Close())
}

// hashEntry copies one file of the archive to w and returns its entry.
func hashEntry(w io.Writer, name string, r io.Reader) (Entry, error) {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), r)
	if err != nil {
		return Entry{}, fmt.Errorf("unpack %s: %w", name, err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	return Entry{Path: name, Size: n, SHA256: sum}, checkFileName(name, sum)
}

// checkFileName makes sure a stored file holds what its name says: files
// are named by their SHA-256 (files/sha256/ab/cdef…), and the server trusts
// that name. A backup whose manifest was rewritten to match swapped bytes
// is refused here.
func checkFileName(name, sum string) error {
	if !strings.HasPrefix(name, filesDir) {
		return nil
	}
	if hash, ok := storedHash(name); !ok || hash != sum {
		return errWrongName(name)
	}
	return nil
}

// storedHash is the SHA-256 in a stored file's path in the archive. ok is
// false for any other path, also one that differs only in upper and lower
// case, which some disks take for the same.
func storedHash(name string) (sha string, ok bool) {
	rest, ok := strings.CutPrefix(name, filesDir+"sha256/")
	dir, file, _ := strings.Cut(rest, "/")
	sha = dir + file
	return sha, ok && len(dir) == 2 && media.ValidSHA256(sha)
}

func errWrongName(name string) error {
	return fmt.Errorf("%s does not hold the file its name says: the backup is damaged or was changed", name)
}
