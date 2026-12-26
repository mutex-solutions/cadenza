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
	if r.dialect == sqlstore.SQLite {
		return nil
	}
	if r.tx == nil {
		return kernel.Internal(nil, "lock the handles outside a transaction")
	}
	if _, err := r.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", sqlstore.HandlesLock); err != nil {
		return kernel.Internal(err, "lock the handles")
	}
	return nil
}

// LockOwner takes a transaction-scoped advisory lock for owner (sqlstore.LockAccount),
// so two concurrent transactions cannot both pass a count-then-insert limit
// (invite counts, copy limits, artifact quota). SQLite already runs one
// writer transaction at a time.
func (r *repo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	if r.dialect == sqlstore.SQLite {
		return nil
	}
	if r.tx == nil {
		return kernel.Internal(nil, "lock owner outside a transaction")
	}
	return sqlstore.LockAccount(ctx, r.tx, r.dialect, owner)
}
