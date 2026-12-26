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
	"sort"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// Target is the server a backup is taken from or restored into, as its
// configuration names it.
type Target struct {
	KeyFingerprint string
	Database       string // "sqlite:<path>" or "postgres://…"
	// BlobDir is the trial-mode file folder (<data dir>/blobs); empty when
	// files are in S3.
	BlobDir string
	// WorkDir holds temporary copies while a backup is written or read.
	WorkDir string
}

func (t Target) engine() (string, string) {
	if p, ok := strings.CutPrefix(t.Database, "sqlite:"); ok {
		return "sqlite", p
	}
	return "postgres", t.Database
}

// Create writes a backup of t to out, which must not exist yet. version is
// the running cadenza-server's. The archive is read back the way Restore
// reads it before it gets its name, so a backup that succeeds can be restored.
// When ctx ends, Create stops and leaves nothing behind.
func Create(ctx context.Context, t Target, out, version string) (Manifest, error) {
	return create(ctx, t, out, version, defaultLimits, nil)
}

// create is Create with afterSnapshot run between the database snapshot and
// copying the files; tests use it to delete a blob in that window. Production
// passes nil.
func create(ctx context.Context, t Target, out, version string, lim limits, afterSnapshot func()) (Manifest, error) {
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
	// The database first, with the hashes its files table references:
	// deletion and retention can remove those bytes from disk while the
	// backup copies them, so the files are verified against this list.
	var refs []string
	if engine == "sqlite" {
		m.SchemaVersion, refs, err = sqlite.Snapshot(ctx, db, filepath.Join(work, sqliteName), &m.KeyFingerprint)
	} else {
		m.SchemaVersion, m.Tables, refs, err = postgres.Snapshot(ctx, db, work, &m.KeyFingerprint)
	}
	if err != nil {
		return Manifest{}, err
	}
	m.SecretsWrapped = m.KeyFingerprint != ""
	if afterSnapshot != nil {
		afterSnapshot()
	}
	partial := out + ".partial"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return Manifest{}, fmt.Errorf("%s is already there: another backup is writing it, or one was stopped before it could clean up; if none is running, delete that file and try again", partial)
	}
	if err != nil {
		return Manifest{}, fmt.Errorf("create the backup file: %w", err)
	}
	err = writeArchive(ctx, f, work, t.BlobDir, &m)
	if err == nil && t.BlobDir != "" {
		err = checkReferencedFiles(&m, refs)
	}
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return Manifest{}, errors.Join(err, os.Remove(partial))
	}
	if err := verify(ctx, partial, lim); err != nil {
		return Manifest{}, errors.Join(fmt.Errorf("the backup was written but can't be read back, so it was not kept: %w", err), os.Remove(partial))
	}
	if _, err := os.Stat(out); err == nil {
		return Manifest{}, errors.Join(fmt.Errorf("%s already exists; pick another name", out), os.Remove(partial))
	}
	return m, os.Rename(partial, out)
}

// writeArchive writes the database copies in work, the files under blobDir
// and, last, the manifest.
func writeArchive(ctx context.Context, w io.Writer, work, blobDir string, m *Manifest) error {
	gz := gzip.NewWriter(w)
	a := &archive{ctx: ctx, tw: tar.NewWriter(gz), m: m}
	err := addTree(a, work, databaseDir, false)
	if err == nil && blobDir != "" {
		m.Storage = StorageDisk
		// Retention may delete a file no owner holds while the tree is
		// walked; skipping a vanished entry keeps copying the rest, and
		// checkReferencedFiles afterwards fails if the database needs it.
		err = addTree(a, filepath.Join(blobDir, "sha256"), filesDir+"sha256/", true)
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
	ctx context.Context
	tw  *tar.Writer
	m   *Manifest
}

// addTree adds every regular file under dir as prefix + its relative path.
// When tolerateMissing is set, entries that disappear while the tree is
// walked are skipped (a missing root adds nothing: a server that never
// stored a file); otherwise any error fails the backup.
func addTree(a *archive, dir, prefix string, tolerateMissing bool) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if tolerateMissing && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := prefix + filepath.ToSlash(rel)
		if err := a.add(p, name); err != nil {
			if tolerateMissing && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if strings.HasPrefix(name, filesDir) {
			a.m.Files++
		}
		return nil
	})
	if tolerateMissing && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// checkReferencedFiles fails unless the archive holds every file hash the
// database snapshot references. A file deleted from disk while the backup
// ran must not turn into a silently incomplete backup.
func checkReferencedFiles(m *Manifest, shas []string) error {
	have := make(map[string]bool, m.Files)
	for _, e := range m.Entries {
		rest, ok := strings.CutPrefix(e.Path, filesDir+"sha256/")
		if !ok {
			continue
		}
		want := strings.ReplaceAll(rest, "/", "")
		if strings.Count(rest, "/") != 1 || e.SHA256 != want {
			return fmt.Errorf("stored file %s does not match its hash %s (content is %s): file storage is corrupt", e.Path, want, e.SHA256)
		}
		have[want] = true
	}
	if len(shas) == 0 {
		return nil
	}
	var missing []string
	for _, sha := range shas {
		if !have[sha] {
			missing = append(missing, sha)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("backup is incomplete: the database references %d stored file(s) missing from disk: %s; "+
		"if deletion was running while the backup ran, run it again, otherwise restore them from another backup or remove their database rows",
		len(missing), strings.Join(missing, ", "))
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
	n, err := io.Copy(io.MultiWriter(a.tw, h), stoppable{a.ctx, f})
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	a.m.Entries = append(a.m.Entries, Entry{Path: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))})
	return nil
}
