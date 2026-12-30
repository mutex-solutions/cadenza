package sqlstore

import (
	"context"
	"errors"
)

// What the engines call a statement that didn't get its turn in time.
const (
	pgQueryCanceled   = "57014" // Postgres SQLSTATE query_canceled
	sqliteBusy        = 5       // SQLITE_BUSY
	sqliteLocked      = 6       // SQLITE_LOCKED
	sqliteInterrupted = 9       // SQLITE_INTERRUPT
)

// IsLate reports whether err says only that the time was up before the
// database was done, which happens to a busy one as well as to one that hangs.
func IsLate(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) {
		return pg.SQLState() == pgQueryCanceled || pg.SQLState() == pgLockNotAvailable
	}
	var lite interface{ Code() int }
	if errors.As(err, &lite) {
		switch lite.Code() & 0xff { // the primary code of an extended one
		case sqliteBusy, sqliteLocked, sqliteInterrupted:
			return true
		}
	}
	return false
}
