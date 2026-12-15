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
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// BeforeRestoreSuffix names the database a forced restore replaced, kept
// next to it (with its -wal and -shm) until the next forced restore.
const BeforeRestoreSuffix = ".before-restore"

// Snapshot copies the database file at path into dst (which must not
// exist) with VACUUM INTO, and returns the copy's schema version. VACUUM
// INTO reads inside one transaction, so the copy is consistent even while a
// server writes; it takes no writer claim and changes nothing, not even the
// schema of an older database.
func Snapshot(ctx context.Context, path, dst string) (int64, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", fileURI(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return 0, fmt.Errorf("copy the database: %w", err)
	}
	return checkCopy(ctx, dst)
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
	db, err := sql.Open("sqlite", fileURI(path, "mode=ro"))
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return 0, fmt.Errorf("check the database copy: %w", err)
	}
	if result != "ok" {
		return 0, fmt.Errorf("the database copy is damaged: %s", result)
	}
	if err := checkSearchIndex(ctx, db); err != nil {
		return 0, err
	}
	return sqlstore.SchemaVersion(ctx, db)
}

// Restore puts the database copy src, taken at schema version want, at path
// and brings its schema up to date. The copy must pass PRAGMA
// integrity_check and be at version want. The server must be stopped:
// Restore takes the same claim a server takes and fails with
// OtherWriterError while one runs. An existing database at path is replaced
// only with force, and then kept as path + BeforeRestoreSuffix.
func Restore(ctx context.Context, src, path string, want int64, force bool) error {
	if got, err := checkCopy(ctx, src); err != nil {
		return err
	} else if got != want {
		return fmt.Errorf("the database in the backup is at schema version %d, but its manifest says %d: the backup is damaged", got, want)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create the database folder: %w", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("claim the database: %w", err)
	}
	defer lock.Close()
	if err := lockFile(lock); errors.Is(err, errLocked) {
		return sqlstore.OtherWriterError()
	} else if err != nil {
		return fmt.Errorf("claim the database: %w", err)
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() > 0 {
		if !force {
			return kernel.Conflict("a database already exists at %s", path).
				WithFix("restore into an empty data folder, or pass --force to replace it")
		}
		if err := keepOld(path); err != nil {
			return err
		}
	}
	tmp := path + ".restoring"
	if err := copyFile(src, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return errors.Join(fmt.Errorf("put the database in place: %w", err), os.Remove(tmp))
	}
	st, err := Open(ctx, path)
	if err != nil {
		return fmt.Errorf("migrate the restored database: %w", err)
	}
	return st.Close()
}

// keepOld moves the database at path, with its -wal and -shm, aside to
// path + BeforeRestoreSuffix. One kept there already is never replaced: a
// forced restore tried again would otherwise put the backup's own database
// over the one it was meant to keep, so later ones go to a numbered name.
func keepOld(path string) error {
	base := path + BeforeRestoreSuffix
	for n := 1; fileExists(base); n++ {
		base = fmt.Sprintf("%s%s.%d", path, BeforeRestoreSuffix, n)
	}
	for _, side := range []string{"", "-wal", "-shm"} {
		from, to := path+side, base+side
		if err := os.Rename(from, to); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("keep the old database as %s: %w", to, err)
		}
	}
	return nil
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
