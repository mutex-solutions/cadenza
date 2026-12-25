package postgres

import (
	"context"
	"hash/fnv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ownerLockClass namespaces per-account advisory locks apart from the
// single-key writer claim (writerLockKey).
const ownerLockClass int64 = 0x63616401 // "cad" + 1

// handlesLock is the advisory lock of everyone's handles. No account's lock
// shares its class.
const handlesLock int64 = (ownerLockClass + 1) << 32

// LockHandles lets one transaction at a time change who has which handle, so
// two can't both find one free. Take it after LockOwner and HoldArtifact.
func (r *repo) LockHandles(ctx context.Context) error {
	if r.tx == nil {
		return kernel.Internal(nil, "lock the handles outside a transaction")
	}
	if _, err := r.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", handlesLock); err != nil {
		return kernel.Internal(err, "lock the handles")
	}
	return nil
}

// LockOwner takes a transaction-scoped advisory lock for owner, so two
// concurrent transactions cannot both pass a count-then-insert limit (invite
// counts, copy limits, artifact quota). PostgreSQL releases it on commit or
// rollback; it serializes only transactions of the same account.
func (r *repo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	if r.tx == nil {
		return kernel.Internal(nil, "lock owner outside a transaction")
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(owner))
	key := ownerLockClass<<32 | int64(h.Sum32())
	if _, err := r.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", key); err != nil {
		return kernel.Internal(err, "lock account %s", owner)
	}
	return nil
}
