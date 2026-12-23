// What keeps a stored file and the purge that forgets files apart: a
// transaction that stores a use of a file holds the file's record, and a purge
// forgets a record only while it alone holds it.

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// pgLockNotAvailable is the SQLSTATE of a NOWAIT lock another transaction has.
const pgLockNotAvailable = "55P03"

// KeepFiles holds the owner's records of the files until tx ends, together
// with any other transaction that keeps them, and returns the files the owner
// has no record of. SQLite runs one writer at a time, so reading is enough.
func KeepFiles(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, sha256s []string) (missing []string, err error) {
	return lockFiles(ctx, tx, d, owner, sha256s, " FOR KEY SHARE")
}

// ClaimFiles holds the owner's records of the files for tx alone, or fails
// with a Conflict if another transaction has one. It never waits, so a purge
// can't be part of a deadlock over files.
func ClaimFiles(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, sha256s []string) error {
	_, err := lockFiles(ctx, tx, d, owner, sha256s, " FOR UPDATE NOWAIT")
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) && pg.SQLState() == pgLockNotAvailable {
		return kernel.Conflict("a file is being used by another change").WithFix("try again")
	}
	return err
}

func lockFiles(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, sha256s []string, lock string) ([]string, error) {
	if len(sha256s) == 0 {
		return nil, nil
	}
	if tx == nil {
		return nil, kernel.Internal(nil, "lock files outside a transaction")
	}
	if d != Postgres {
		lock = ""
	}
	marks, args := make([]string, len(sha256s)), []any{string(owner)}
	missing := make(map[string]bool, len(sha256s))
	for i, sha := range sha256s {
		args = append(args, sha)
		marks[i] = placeholder(d, len(args))
		missing[sha] = true
	}
	q := "SELECT sha256 FROM files WHERE owner_id = " + placeholder(d, 1) + " AND sha256 IN (" + strings.Join(marks, ", ") + ") ORDER BY sha256" + lock //nolint:gosec // only placeholders are joined; values are bound
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, kernel.Internal(err, "lock files")
	}
	defer rows.Close()
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			return nil, kernel.Internal(err, "lock files")
		}
		delete(missing, sha)
	}
	if err := rows.Err(); err != nil {
		return nil, kernel.Internal(err, "lock files")
	}
	var out []string
	for _, sha := range sha256s {
		if missing[sha] {
			delete(missing, sha)
			out = append(out, sha)
		}
	}
	return out, nil
}
