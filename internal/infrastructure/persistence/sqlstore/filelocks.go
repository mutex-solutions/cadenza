// What keeps a stored file and the purge that forgets files apart: a
// transaction that stores a use of a file holds the file's record, and a purge
// forgets a record only while it alone holds it.

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// pgLockNotAvailable is the SQLSTATE of a NOWAIT lock another transaction has.
const pgLockNotAvailable = "55P03"

// lockBatch is how many files one statement names. Engines limit how many
// values a statement takes, and an artifact may have more files than that.
const lockBatch = 1000

// KeepFiles holds the owner's records of the files until tx ends, together
// with any other transaction that keeps them, and returns the files the owner
// has no record of. SQLite runs one writer at a time, so reading is enough.
func KeepFiles(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, sha256s []string) (missing []string, err error) {
	held, err := lockFiles(ctx, tx, d, owner, sha256s, " FOR KEY SHARE")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(held))
	for _, sha := range held {
		seen[sha] = true
	}
	for _, sha := range sha256s {
		if !seen[sha] {
			seen[sha] = true
			missing = append(missing, sha)
		}
	}
	return missing, nil
}

// ClaimFiles holds the owner's records of the files for tx alone, or fails
// with a Conflict if another transaction has one. It never waits, so a purge
// can't be part of a deadlock over files. It returns the files it holds: a
// file without a record can't be held, and may get one at any moment, so the
// caller must leave it alone.
func ClaimFiles(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, sha256s []string) (held []string, err error) {
	held, err = lockFiles(ctx, tx, d, owner, sha256s, " FOR UPDATE NOWAIT")
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) && pg.SQLState() == pgLockNotAvailable {
		return nil, kernel.Conflict("a file is being used by another change").WithFix("try again")
	}
	return held, err
}

// lockFiles locks the records there are, always in the order of their hashes,
// and returns them in that order.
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
	var held []string
	for batch := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(sha256s))), lockBatch) {
		args := []any{string(owner)}
		q := "SELECT sha256 FROM files WHERE owner_id = " + placeholder(d, 1) + " AND sha256 IN (" + marks(d, &args, batch) + ") ORDER BY sha256" + lock //nolint:gosec // only placeholders are joined; values are bound
		err := eachRow(ctx, tx, q, args, func(rows *sql.Rows) error {
			var sha string
			if err := rows.Scan(&sha); err != nil {
				return err
			}
			held = append(held, sha)
			return nil
		})
		if err != nil {
			return nil, kernel.Internal(err, "lock files")
		}
	}
	return held, nil
}

// marks adds values to args and returns their placeholders, for an IN list.
func marks(d Dialect, args *[]any, values []string) string {
	out := make([]string, len(values))
	for i, v := range values {
		*args = append(*args, v)
		out[i] = placeholder(d, len(*args))
	}
	return strings.Join(out, ", ")
}
