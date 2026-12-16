package postgres

import (
	"context"
	"database/sql"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// writerLockHeldQuery reports whether the advisory lock for the writer key is
// granted to backend pid in the current database.
const writerLockHeldQuery = `SELECT EXISTS (
  SELECT 1 FROM pg_locks
  WHERE locktype = 'advisory' AND granted AND objsubid = 1
    AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
    AND pid = $1
    AND ((classid::bigint << 32) | objid::bigint) = $2)`

// writerFence tracks the backend PID of the dedicated lock connection. Before
// any claim it is inactive; after a claim is lost or released it has claimed
// set but no confirmed PID, which refuses writes until Claim records a
// reacquired connection.
type writerFence struct {
	mu      sync.RWMutex
	claimed bool
	pid     int32
}

func (f *writerFence) Claim(pid int32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claimed = true
	f.pid = pid
}

func (f *writerFence) Unconfirmed() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claimed {
		f.pid = 0
	}
}

func (f *writerFence) current() (claimed bool, pid int32) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.claimed, f.pid
}

// VerifyTx refuses a transaction whose commit would not come from the server
// holding the writer lock: the lock is looked up against the backend PID of
// the dedicated lock connection, so a dropped connection stops writes at
// once, before the monitor's next check.
func (f *writerFence) VerifyTx(ctx context.Context, tx *sql.Tx) error {
	claimed, pid := f.current()
	if !claimed {
		return nil
	}
	if pid == 0 {
		return sqlstore.WriterLostError()
	}
	var held bool
	if err := tx.QueryRowContext(ctx, writerLockHeldQuery, pid, writerLockKey).Scan(&held); err != nil {
		return kernel.Internal(err, "check the database writer lock")
	}
	if !held {
		return sqlstore.WriterLostError()
	}
	return nil
}
