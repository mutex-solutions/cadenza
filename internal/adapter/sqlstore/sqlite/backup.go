package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Snapshot copies the database file at path into dst (which must not
// exist) with VACUUM INTO, and returns the copy's schema version. VACUUM
// INTO reads inside one transaction, so the copy is consistent even while a
// server writes; it takes no writer claim and changes nothing, not even the
// schema of an older database.
func Snapshot(ctx context.Context, path, dst string) (int64, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return 0, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return 0, fmt.Errorf("copy the database: %w", err)
	}
	cp, err := sql.Open("sqlite", "file:"+dst+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer cp.Close()
	return sqlstore.SchemaVersion(ctx, cp)
}

// Restore puts the database copy src at path and brings its schema up to
// date. The server must be stopped: Restore takes the same claim a server
// takes and fails with OtherWriterError while one runs. An existing
// database at path is replaced only with force.
func Restore(ctx context.Context, src, path string, force bool) error {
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
	if fi, err := os.Stat(path); err == nil && fi.Size() > 0 && !force {
		return kernel.Conflict("a database already exists at %s", path).
			WithFix("restore into an empty data folder, or pass --force to replace it")
	}
	tmp := path + ".restoring"
	if err := copyFile(src, tmp); err != nil {
		return err
	}
	for _, side := range []string{path + "-wal", path + "-shm"} {
		if err := os.Remove(side); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(fmt.Errorf("remove the old database's %s: %w", side, err), os.Remove(tmp))
		}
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
