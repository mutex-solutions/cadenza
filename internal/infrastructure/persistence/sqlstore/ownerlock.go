package sqlstore

import (
	"context"
	"database/sql"
	"hash/fnv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ownerLockClass namespaces per-account advisory locks apart from the
// single-key writer claim (postgres/writer.go).
const ownerLockClass int64 = 0x63616401 // "cad" + 1

// LockAccount takes the transaction-scoped lock of an account, so of two
// transactions that change something of the same account the second sees what
// the first did: a count before an insert, or who may open an artifact.
// PostgreSQL releases it on commit or rollback. SQLite has one writer at a time.
func LockAccount(ctx context.Context, tx *sql.Tx, d Dialect, id kernel.OwnerID) error {
	if d != Postgres {
		return nil
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	key := ownerLockClass<<32 | int64(h.Sum32())
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", key); err != nil {
		return kernel.Internal(err, "lock account %s", id)
	}
	return nil
}
