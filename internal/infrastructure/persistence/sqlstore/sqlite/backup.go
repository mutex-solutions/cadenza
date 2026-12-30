package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// BeforeRestoreSuffix names the database a forced restore replaced, kept
// next to it (with its -wal and -shm) until the next forced restore.
const BeforeRestoreSuffix = ".before-restore"

// fileURI is an SQLite URI for path, which may hold ?, # or %.
func fileURI(path, query string) string {
	esc := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(path))
	return "file:" + esc + "?" + query
}

// checkCopy opens a database copy read-only, checks it is whole
// (PRAGMA integrity_check, and its search index matches its threads) and
// returns its schema version.
func checkCopy(ctx context.Context, path string) (int64, error) {
	v, _, err := checkedCopy(ctx, path)
	return v, err
}

// checkedCopy is checkCopy plus the distinct file hashes the copy's files
// table references.
func checkedCopy(ctx context.Context, path string, fingerprint ...*string) (int64, []string, error) {
	db, err := sql.Open("sqlite", fileURI(path, "mode=ro"))
	if err != nil {
		return 0, nil, err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return 0, nil, fmt.Errorf("check the database copy: %w", err)
	}
	if result != "ok" {
		return 0, nil, fmt.Errorf("the database copy is damaged: %s", result)
	}
	if err := checkSearchIndex(ctx, db); err != nil {
		return 0, nil, err
	}
	v, err := sqlstore.SchemaVersion(ctx, db)
	if err != nil {
		return 0, nil, err
	}
	if len(fingerprint) > 0 {
		if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(value),'') FROM settings WHERE key='secret_key_fingerprint'`).Scan(fingerprint[0]); err != nil {
			return 0, nil, err
		}
	}
	refs, err := referencedFiles(ctx, db)
	return v, refs, err
}

// referencedFiles lists the distinct file hashes the database records in
// its files table: the blobs a backup of it needs.
func referencedFiles(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT sha256 FROM files WHERE sha256 <> '' ORDER BY sha256`)
	if err != nil {
		return nil, fmt.Errorf("list referenced files: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			return nil, fmt.Errorf("list referenced files: %w", err)
		}
		out = append(out, sha)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list referenced files: %w", err)
	}
	return out, nil
}

// RestoreSteps are what the caller of Restore does in between.
type RestoreSteps struct {
	// Files puts the stored files in place. It runs last, still under the
	// claim, so no server starts on a database whose files are not there yet.
	Files func() error
	// Reached, unless nil, hears each step that is done, for tests.
	Reached func(step string)
}

func (s *RestoreSteps) files() error {
	if s == nil {
		return nil
	}
	return s.Files()
}

func (s *RestoreSteps) done(step string) {
	if s != nil && s.Reached != nil {
		s.Reached(step)
	}
}

// Restore puts the database copy src, taken at schema version want, at path
// and brings its schema up to date. The copy must pass PRAGMA
// integrity_check and be at version want. The server must be stopped:
// Restore takes the same claim a server takes and fails with
// OtherWriterError while one runs. An existing database at path is replaced
// only with force; kept is the file it is kept as then. The copy is made
// ready beside path first: when that fails, nothing has changed. From the
// first change until the files are there a mark beside path keeps servers and backups
// away (checkRestoreFinished). steps may be nil.
func Restore(ctx context.Context, src, path string, want int64, force bool, steps *RestoreSteps) (kept string, err error) {
	if got, err := checkCopy(ctx, src); err != nil {
		return "", err
	} else if got != want {
		return "", fmt.Errorf("the database in the backup is at schema version %d, but its manifest says %d: the backup is damaged", got, want)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create the database folder: %w", err)
	}
	lock, err := lockDatabaseFile(path)
	if err != nil {
		return "", err
	}
	lockOwned := true
	defer func() {
		if lockOwned {
			lock.Close()
		}
	}()
	if kept, err = replaceDatabase(ctx, src, path, force, steps); err != nil {
		return kept, err
	}
	st, err := openWrapped(ctx, path, nil, nil, lock)
	lockOwned = false // openWrapped owns the lock now, even if it failed
	if err != nil {
		return kept, fmt.Errorf("migrate the restored database: %w", err)
	}
	if _, err := st.p.ExecContext(ctx, sqlstore.ForgetUpdateSchedule); err != nil {
		return kept, errors.Join(fmt.Errorf("restart the update check's schedule: %w", err), st.Close())
	}
	// Keep the claim through Close and until the mark is gone. A second
	// restore must not start while this one can still remove its mark.
	release := st.file.take()
	defer func() { err = errors.Join(err, release()) }()
	steps.done("database up to date")
	if err := errors.Join(steps.files(), st.Close()); err != nil {
		return kept, err
	}
	steps.done("files in place")
	return kept, unmark(path)
}

// replaceDatabase puts the copy src at path and moves the database that is
// there aside to kept, with force. The caller holds the claim.
func replaceDatabase(ctx context.Context, src, path string, force bool, steps *RestoreSteps) (kept string, err error) {
	fi, err := os.Stat(path)
	replaces := err == nil && fi.Size() > 0
	if replaces && !force {
		return "", kernel.Conflict("a database already exists at %s", path).
			WithFix("restore into an empty data folder, or pass --force to replace it")
	}
	tmp := path + ".restoring"
	if err := prepareCopy(ctx, src, tmp); err != nil {
		return "", errors.Join(err, removeCopy(tmp))
	}
	if err := markUnfinished(path); err != nil {
		return "", errors.Join(err, removeCopy(tmp))
	}
	steps.done("begun")
	if replaces {
		if kept, err = keepOld(path); err != nil {
			return kept, err
		}
		steps.done("old database aside")
	}
	if err := os.Rename(tmp, path); err != nil {
		return kept, errors.Join(fmt.Errorf("put the database in place: %w", err), removeCopy(tmp))
	}
	steps.done("database in place")
	return kept, nil
}

// prepareCopy copies the database src to tmp and closes the requests for a
// key there, so that none is ever open in a restored database. What an
// earlier restore left at tmp goes first: its journal belongs to other data.
func prepareCopy(ctx context.Context, src, tmp string) error {
	if err := removeCopy(tmp); err != nil {
		return err
	}
	if err := copyFile(src, tmp); err != nil {
		return err
	}
	return closeKeyRequests(ctx, tmp)
}

// removeCopy deletes the copy at tmp with what SQLite writes beside it.
func removeCopy(tmp string) error {
	var errs []error
	for _, side := range []string{"", "-journal", "-wal", "-shm"} {
		if err := os.Remove(tmp + side); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// closeKeyRequests closes the open requests for a key in the database copy at
// path, unless it is from before there were any.
func closeKeyRequests(ctx context.Context, path string) (err error) {
	d, err := sql.Open("sqlite", fileURI(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Close()) }()
	var tables int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'key_requests'`).Scan(&tables); err != nil || tables == 0 {
		return err
	}
	return store.CloseRestoredKeyRequests(ctx, d)
}

// keepOld moves the database at path, with its -wal and -shm, aside to
// path + BeforeRestoreSuffix. One kept there already is never replaced: a
// forced restore tried again would otherwise put the backup's own database
// over the one it was meant to keep, so later ones go to a numbered name. The
// database goes last: cut off between, the next restore finds it and puts it
// beside the -wal that is there already, and no -wal is left for the restored
// database to read. It returns the name.
func keepOld(path string) (string, error) {
	base := path + BeforeRestoreSuffix
	for n := 1; fileExists(base); n++ {
		base = fmt.Sprintf("%s%s.%d", path, BeforeRestoreSuffix, n)
	}
	for _, side := range []string{"-wal", "-shm", ""} {
		from, to := path+side, base+side
		if err := os.Rename(from, to); err != nil && !errors.Is(err, os.ErrNotExist) {
			return base, fmt.Errorf("keep the old database as %s: %w", to, err)
		}
	}
	return base, nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}
