package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// Restore puts the backup in file into t. Every entry is checked against
// the manifest before anything is written; the database must be empty (or
// force given) and its server stopped; the schema is then migrated to this
// release. Files are copied into t.BlobDir when the backup has them, also
// over a file there whose bytes no longer match its name.
func Restore(ctx context.Context, t Target, file string, force bool) (Manifest, error) {
	total, database, err := measure(file)
	if err != nil {
		return Manifest{}, err
	}
	free, freeErr := freeBytes(t.WorkDir)
	if err := checkSpace(total, database, free, freeErr); err != nil {
		return Manifest{}, err
	}
	work, err := os.MkdirTemp(t.WorkDir, ".cadenza-restore-*")
	if err != nil {
		return Manifest{}, fmt.Errorf("make a work folder: %w", err)
	}
	defer os.RemoveAll(work)
	m, err := extract(file, work, defaultLimits)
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
		if err := placeFiles(filepath.Join(work, "files", "sha256"), filepath.Join(t.BlobDir, "sha256")); err != nil {
			return m, fmt.Errorf("the database is restored but its files are not all in place; fix this and restore again with --force: %w", err)
		}
	}
	return m, nil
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

// placeFiles moves the unpacked files into the server's file folder. A file
// already there is kept only when its bytes still match its name: a damaged
// or unreadable one is replaced with the backup's, which was checked.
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
		if holdsItsHash(dst, strings.ReplaceAll(filepath.ToSlash(rel), "/", "")) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		return os.Rename(p, dst) //nolint:gosec // p is in the restore's own work folder, made by MkdirTemp
	})
}

// holdsItsHash reports whether path is a file that can be read whole and
// whose content has the SHA-256 sum.
func holdsItsHash(path, sum string) bool {
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == sum
}
