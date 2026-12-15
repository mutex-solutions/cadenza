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
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxManifest bounds the manifest read into memory.
const maxManifest = 64 << 20

// Restore puts the backup in file into t. Every entry is checked against
// the manifest before anything is written; the database must be empty (or
// force given) and its server stopped; the schema is then migrated to this
// release. Files are copied into t.BlobDir when the backup has them.
func Restore(ctx context.Context, t Target, file string, force bool) (Manifest, error) {
	total, database, err := measure(file)
	if err != nil {
		return Manifest{}, err
	}
	free, freeErr := freeBytes(t.WorkDir)
	if err := checkSpace(total, database, t.MaxBytes, free, freeErr); err != nil {
		return Manifest{}, err
	}
	work, err := os.MkdirTemp(t.WorkDir, ".cadenza-restore-*")
	if err != nil {
		return Manifest{}, fmt.Errorf("make a work folder: %w", err)
	}
	defer os.RemoveAll(work)
	m, err := extract(file, work)
	if err != nil {
		return Manifest{}, err
	}
	if err := fits(m, t, force); err != nil {
		return m, err
	}
	engine, db := t.engine()
	if engine == "sqlite" {
		err = sqlite.Restore(ctx, filepath.Join(work, filepath.FromSlash(sqliteFile)), db, m.SchemaVersion, force)
	} else {
		err = postgres.Restore(ctx, db, postgres.RestoreInput{Dir: filepath.Join(work, filepath.FromSlash(databaseDir)),
			Tables: m.Tables, SchemaVersion: m.SchemaVersion, Force: force})
	}
	if err != nil {
		return m, err
	}
	if m.Files > 0 {
		err = placeFiles(filepath.Join(work, "files", "sha256"), filepath.Join(t.BlobDir, "sha256"))
	}
	return m, err
}

// fits checks that the backup can go into t before anything is written.
func fits(m Manifest, t Target, force bool) error {
	engine, _ := t.engine()
	if m.Engine != engine {
		return kernel.Invalid("this is a %s backup and the server uses %s", m.Engine, engine).
			WithFix("restore it into a server configured with the same database engine")
	}
	if err := m.checkDatabase(); err != nil {
		return err
	}
	latest, err := sqlstore.LatestVersion(engine)
	if err != nil {
		return err
	}
	if m.SchemaVersion > latest {
		return kernel.Invalid("this backup was made by cadenza-server %s, newer than this one", m.CadenzaVersion).
			WithFix("restore it with cadenza-server %s or later", m.CadenzaVersion)
	}
	if m.Files == 0 {
		return nil
	}
	if t.BlobDir == "" {
		return kernel.Invalid("this backup holds %d files from disk storage, and this server keeps files in S3", m.Files).
			WithFix("restore into a server with disk storage (no CADENZA_S3_BUCKET), then copy the files to the bucket")
	}
	entries, err := os.ReadDir(filepath.Join(t.BlobDir, "sha256"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(entries) > 0 && !force {
		return kernel.Conflict("%s already holds files", t.BlobDir).WithFix("restore into an empty data folder, or pass --force")
	}
	return nil
}

// extract unpacks the archive into work, checking every entry against the
// manifest, and returns the manifest.
func extract(file, work string) (Manifest, error) {
	f, err := os.Open(file)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Manifest{}, fmt.Errorf("%s is not a Cadenza backup: %w", file, err)
	}
	tr := tar.NewReader(gz)
	got := map[string]Entry{}
	var m Manifest
	var sawManifest bool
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
			if err := json.NewDecoder(io.LimitReader(tr, maxManifest)).Decode(&m); err != nil {
				return Manifest{}, fmt.Errorf("read the manifest: %w", err)
			}
			sawManifest = true
		case h.Typeflag == tar.TypeReg && allowedPath(h.Name):
			e, err := unpack(tr, work, h.Name)
			if err != nil {
				return Manifest{}, err
			}
			got[h.Name] = e
		default:
			return Manifest{}, fmt.Errorf("the backup has an unexpected entry %q", h.Name)
		}
	}
	if !sawManifest {
		return Manifest{}, fmt.Errorf("%s has no manifest: it is not a complete Cadenza backup", file)
	}
	return m, m.check(got)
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
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), r)
	if err = errors.Join(err, out.Close()); err != nil {
		return Entry{}, fmt.Errorf("unpack %s: %w", name, err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err := checkFileName(name, sum); err != nil {
		return Entry{}, err
	}
	return Entry{Path: name, Size: n, SHA256: sum}, nil
}

// checkFileName makes sure a stored file holds what its name says: files
// are named by their SHA-256 (files/sha256/ab/cdef…), and the server trusts
// that name. A backup whose manifest was rewritten to match swapped bytes
// is refused here.
func checkFileName(name, sum string) error {
	rest, ok := strings.CutPrefix(name, filesDir+"sha256/")
	if !ok {
		return nil
	}
	if strings.Count(rest, "/") != 1 || strings.ReplaceAll(rest, "/", "") != sum || !strings.HasPrefix(rest, sum[:2]+"/") {
		return fmt.Errorf("%s does not hold the file its name says: the backup is damaged or was changed", name)
	}
	return nil
}

// placeFiles moves the unpacked files into the server's file folder. A file
// already there has the same name, so the same bytes: it is kept.
func placeFiles(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if _, err := os.Stat(dst); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		return os.Rename(p, dst) //nolint:gosec // p is in the restore's own work folder, made by MkdirTemp
	})
}
