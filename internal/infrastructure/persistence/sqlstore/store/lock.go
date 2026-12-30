package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// LockHandles lets one transaction at a time change who has which handle, so
// two can't both find one free. Take it last (sharing.Repo). SQLite already
// runs one writer transaction at a time.
func (r *repo) LockHandles(ctx context.Context) error {
	return r.lockGlobal(ctx, sqlstore.HandlesLock, "lock the handles")
}

// LockPairings takes a separate transaction lock for the shared code space.
func (r *repo) LockPairings(ctx context.Context) error {
	const pairingsLock int64 = 0x63616404 << 32
	return r.lockGlobal(ctx, pairingsLock, "lock pairing codes")
}

func (r *repo) lockGlobal(ctx context.Context, key int64, what string) error {
	if r.dialect == sqlstore.SQLite {
		return nil
	}
	if r.tx == nil {
		return kernel.Internal(nil, "%s outside a transaction", what)
	}
	if _, err := r.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", key); err != nil {
		return sqlstore.Fault(err, "%s", what)
	}
	return nil
}

// LockOwner takes a transaction-scoped advisory lock for owner (sqlstore.LockAccount),
// so two concurrent transactions cannot both pass a count-then-insert limit
// (invite counts, copy limits, artifact quota). SQLite already runs one
// writer transaction at a time.
func (r *repo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	return r.LockOwners(ctx, owner)
}

// LockOwners takes the locks of several accounts, the lower id first, in one
// statement.
func (r *repo) LockOwners(ctx context.Context, owners ...kernel.OwnerID) error {
	if r.dialect == sqlstore.SQLite {
		return nil
	}
	if r.tx == nil {
		return kernel.Internal(nil, "lock owner outside a transaction")
	}
	return sqlstore.LockAccounts(ctx, r.tx, r.dialect, owners...)
}
