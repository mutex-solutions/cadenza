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
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// Target is the server a backup is taken from or restored into, as its
// configuration names it.
type Target struct {
	Database string // "sqlite:<path>" or "postgres://…"
	// BlobDir is the trial-mode file folder (<data dir>/blobs); empty when
	// files are in S3.
	BlobDir string
	// WorkDir holds temporary copies while a backup is written or read.
	WorkDir string
	// MaxBytes bounds what a restore unpacks; 0 is DefaultMaxBytes.
	MaxBytes int64
}

func (t Target) engine() (string, string) {
	if p, ok := strings.CutPrefix(t.Database, "sqlite:"); ok {
		return "sqlite", p
	}
	return "postgres", t.Database
}

// Create writes a backup of t to out, which must not exist yet. version is
// the running cadenza-server's.
func Create(ctx context.Context, t Target, out, version string) (Manifest, error) {
	if _, err := os.Stat(out); err == nil {
		return Manifest{}, fmt.Errorf("%s already exists; pick another name", out)
	}
	work, err := os.MkdirTemp(t.WorkDir, ".cadenza-backup-*")
	if err != nil {
		return Manifest{}, fmt.Errorf("make a work folder: %w", err)
	}
	defer os.RemoveAll(work)
	engine, db := t.engine()
	m := Manifest{Format: Format, CadenzaVersion: version, CreatedAt: time.Now().UTC(), Engine: engine, Storage: StorageS3}
	// The database first: files are only ever added, so every file the
	// copied database names is already on disk when the files are copied.
	if engine == "sqlite" {
		m.SchemaVersion, err = sqlite.Snapshot(ctx, db, filepath.Join(work, sqliteName))
	} else {
		m.SchemaVersion, m.Tables, err = postgres.Snapshot(ctx, db, work)
	}
	if err != nil {
		return Manifest{}, err
	}
	partial := out + ".partial"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Manifest{}, fmt.Errorf("create the backup file: %w", err)
	}
	err = writeArchive(f, work, t.BlobDir, &m)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return Manifest{}, errors.Join(err, os.Remove(partial))
	}
	if _, err := os.Stat(out); err == nil {
		return Manifest{}, errors.Join(fmt.Errorf("%s already exists; pick another name", out), os.Remove(partial))
	}
	return m, os.Rename(partial, out)
}

// writeArchive writes the database copies in work, the files under blobDir
// and, last, the manifest.
func writeArchive(w io.Writer, work, blobDir string, m *Manifest) error {
	gz := gzip.NewWriter(w)
	a := &archive{tw: tar.NewWriter(gz), m: m}
	err := addTree(a, work, databaseDir)
	if err == nil && blobDir != "" {
		m.Storage = StorageDisk
		err = addTree(a, filepath.Join(blobDir, "sha256"), filesDir+"sha256/")
	}
	if err != nil {
		return err
	}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := a.tw.WriteHeader(&tar.Header{Name: manifestPath, Mode: 0o600, Size: int64(len(mb)), ModTime: m.CreatedAt}); err != nil {
		return err
	}
	if _, err := a.tw.Write(mb); err != nil {
		return err
	}
	return errors.Join(a.tw.Close(), gz.Close())
}

// archive is a tar being written; each file added is recorded in m.
type archive struct {
	tw *tar.Writer
	m  *Manifest
}

// addTree adds every regular file under dir as prefix + its relative path.
// A missing dir adds nothing (a server that never stored a file).
func addTree(a *archive, dir, prefix string) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := prefix + filepath.ToSlash(rel)
		if err := a.add(p, name); err != nil {
			return err
		}
		if strings.HasPrefix(name, filesDir) {
			a.m.Files++
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (a *archive) add(path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := a.tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(a.tw, h), f)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	a.m.Entries = append(a.m.Entries, Entry{Path: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))})
	return nil
}
