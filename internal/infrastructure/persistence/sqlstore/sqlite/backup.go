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

// Snapshot copies the database file at path into dst (which must not
// exist) with VACUUM INTO, and returns the copy's schema version and the
// distinct SHA-256 hashes its files table references. VACUUM INTO reads
// inside one transaction, so the copy is consistent even while a server
// writes; it takes no writer claim and changes nothing, not even the schema
// of an older database. A database a later version updated is refused before
// it is copied.
func Snapshot(ctx context.Context, path, dst string, fingerprint ...*string) (int64, []string, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, nil, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", fileURI(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, nil, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	if v, err := sqlstore.SchemaVersion(ctx, db); err != nil {
		return 0, nil, err
	} else if err := sqlstore.RefuseLater("sqlite", v); err != nil {
		return 0, nil, err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return 0, nil, fmt.Errorf("copy the database: %w", err)
	}
	return checkedCopy(ctx, dst, fingerprint...)
}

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

// Restore puts the database copy src, taken at schema version want, at path
// and brings its schema up to date. The copy must pass PRAGMA
// integrity_check and be at version want. The server must be stopped:
// Restore takes the same claim a server takes and fails with
// OtherWriterError while one runs. An existing database at path is replaced
// only with force; kept is the file it is kept as then. files, unless nil,
// puts the stored files in place; it runs last, still under the claim, so no
// server starts on a database whose files are not there yet.
func Restore(ctx context.Context, src, path string, want int64, force bool, files func() error) (kept string, err error) {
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
	if fi, err := os.Stat(path); err == nil && fi.Size() > 0 {
		if !force {
			return "", kernel.Conflict("a database already exists at %s", path).
				WithFix("restore into an empty data folder, or pass --force to replace it")
		}
		if kept, err = keepOld(path); err != nil {
			return kept, err
		}
	}
	tmp := path + ".restoring"
	if err := copyFile(src, tmp); err != nil {
		return kept, err
	}
	if err := putInPlace(ctx, tmp, path); err != nil {
		return kept, errors.Join(err, os.Remove(tmp))
	}
	st, err := openWrapped(ctx, path, nil, nil, lock)
	lockOwned = false // openWrapped owns the lock now, even if it failed
	if err != nil {
		return kept, fmt.Errorf("migrate the restored database: %w", err)
	}
	if _, err := st.p.ExecContext(ctx, sqlstore.ForgetUpdateSchedule); err != nil {
		return kept, errors.Join(fmt.Errorf("restart the update check's schedule: %w", err), st.Close())
	}
	if files != nil {
		err = files()
	}
	return kept, errors.Join(err, st.Close())
}

// putInPlace makes the copy tmp the database at path. It closes the requests
// for a key first, so that none is ever open in a restored database.
func putInPlace(ctx context.Context, tmp, path string) error {
	if err := closeKeyRequests(ctx, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("put the database in place: %w", err)
	}
	return nil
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
// over the one it was meant to keep, so later ones go to a numbered name. It
// returns the name.
func keepOld(path string) (string, error) {
	base := path + BeforeRestoreSuffix
	for n := 1; fileExists(base); n++ {
		base = fmt.Sprintf("%s%s.%d", path, BeforeRestoreSuffix, n)
	}
	for _, side := range []string{"", "-wal", "-shm"} {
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
