package sqlstore

import (
	"context"
	"database/sql"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// WriterFence confirms, before a transaction commits, that this server still
// holds its writer claim, and tracks the dedicated lock connection's backend
// PID as it is reclaimed. Nil on engines that need no fence (SQLite).
type WriterFence interface {
	VerifyTx(ctx context.Context, tx *sql.Tx) error
	Claim(pid int32)
	Unconfirmed()
}

// WriterLostError is returned for a write when this server cannot confirm it
// still holds the database writer lock.
func WriterLostError() error {
	return kernel.Conflict("this server lost the database writer lock; the write was refused").
		WithFix("wait for the server to take the writer lock again, or restart it")
}
