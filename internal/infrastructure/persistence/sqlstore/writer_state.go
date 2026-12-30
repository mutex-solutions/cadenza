package sqlstore

import (
	"context"
	"database/sql"
	"errors"
)

// WriterFence confirms, before a transaction commits, that this server still
// holds its writer claim, and tracks the dedicated lock connection's backend
// PID as it is reclaimed. Nil on engines that need no fence (SQLite).
type WriterFence interface {
	VerifyTx(ctx context.Context, tx *sql.Tx) error
	Claim(pid int32)
	Unconfirmed()
}

// errWriterUnconfirmed is the cause in the log of a WriterLostError.
var errWriterUnconfirmed = errors.New("this server can't confirm that it holds the database writer lock; the write was refused")

// WriterLostError is returned for a write when this server cannot confirm it
// still holds the database writer lock: its connection to the database broke.
// It takes the lock again or stops, so waiting helps.
func WriterLostError() error {
	return Fault(AwayConnect(errWriterUnconfirmed), "commit")
}
