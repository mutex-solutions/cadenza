package sqlstore

import (
	"context"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ownerLockClass namespaces per-account advisory locks apart from the
// single-key writer claim (postgres/writer.go).
const ownerLockClass int64 = 0x63616401 // "cad" + 1

// LockAccount takes the transaction-scoped lock of an account, so of two
// transactions that change something of the same account the second sees what
// the first did: a count before an insert, or who may open an artifact.
// PostgreSQL releases it on commit or rollback. SQLite has one writer at a time.
func LockAccount(ctx context.Context, tx Execer, d Dialect, id kernel.OwnerID) error {
	return LockAccounts(ctx, tx, d, id)
}

// LockAccounts takes the locks of several accounts in one statement, the lower
// id first as everywhere, so that no two transactions wait for each other. An
// empty id is nobody's.
func LockAccounts(ctx context.Context, tx Execer, d Dialect, ids ...kernel.OwnerID) error {
	if d != Postgres {
		return nil
	}
	ids = slices.DeleteFunc(slices.Clone(ids), func(id kernel.OwnerID) bool { return id == "" })
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 {
		return nil
	}
	locks, keys := make([]string, len(ids)), make([]any, len(ids))
	for i, id := range ids {
		h := fnv.New32a()
		_, _ = h.Write([]byte(id))
		locks[i], keys[i] = "pg_advisory_xact_lock($"+strconv.Itoa(i+1)+"::bigint)", ownerLockClass<<32|int64(h.Sum32())
	}
	// PostgreSQL works through a select list from left to right.
	if _, err := tx.ExecContext(ctx, "SELECT "+strings.Join(locks, ", "), keys...); err != nil {
		return Fault(err, "lock the accounts %v", ids)
	}
	return nil
}
