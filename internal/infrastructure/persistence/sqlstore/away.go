package sqlstore

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SQLite's primary result codes for a disk that takes nothing more, and for
// one that fails. The low byte of an extended code is its primary one.
const (
	sqliteIOErr = 10 // SQLITE_IOERR
	sqliteFull  = 13 // SQLITE_FULL
)

// pgDiskFull is SQLSTATE disk_full.
const pgDiskFull = "53100"

// Fault is a failed statement as the store returns it. A database that is
// away (gone, starting, read-only, out of connections, its disk full or
// failing) is unavailable: waiting helps. Anything else is internal, a fault
// to look into.
func Fault(err error, format string, args ...any) *kernel.Error {
	away := awayError(err)
	if away == nil {
		return kernel.Internal(err, format, args...)
	}
	away.Err = kernel.Internal(err, format, args...)
	return away
}

func awayError(err error) *kernel.Error {
	var maybe maybeStored
	switch {
	case IsFull(err):
		return kernel.Unavailable("the disk of the server's database is full, so nothing can be saved").
			WithFix("try again once whoever runs the server has made room on it").WithReason(kernel.ReasonDatabaseAway)
	case !isAway(err):
		return nil
	case errors.As(err, &maybe):
		return kernel.Unavailable("the server's database went away while this was being saved, so it may have been stored").
			WithFix("look whether it is there before you try again").WithReason(kernel.ReasonDatabaseAwayUnsure)
	}
	return kernel.Unavailable("the server's database is not available right now").
		WithFix("try again shortly").WithReason(kernel.ReasonDatabaseAway)
}

// AwayConnect marks err, a connection that could not be made, as the database
// being away, whatever went wrong on the way to it. A refused password or a
// missing database stays what it is: waiting doesn't help there.
func AwayConnect(err error) error {
	switch state := sqlState(err); {
	case err == nil, strings.HasPrefix(state, "28"), strings.HasPrefix(state, "3D"), strings.HasPrefix(state, "42"):
		return err
	}
	return noConnection{err}
}

type noConnection struct{ error }

func (e noConnection) Unwrap() error { return e.error }

// maybeStored marks a write whose answer was lost: the database may have
// stored it all the same.
type maybeStored struct{ error }

func (e maybeStored) Unwrap() error { return e.error }

// LostWrite marks err, how a commit or a write of its own ended, when nobody
// knows whether the database stored it.
func LostWrite(err error) error {
	if !isAway(err) || IsFull(err) || neverRan(err) {
		return err
	}
	return maybeStored{err}
}

// neverRan reports whether the database refused a statement before it ran, or
// never got it.
func neverRan(err error) bool {
	if notSent(err) {
		return true
	}
	state := sqlState(err)
	return state == "25006" || state == "57P03" || strings.HasPrefix(state, "53")
}

// notSent reports whether there was no connection to send the statement on:
// the pool gives ErrBadConn, and the Postgres driver SafeToRetry, only then.
func notSent(err error) bool {
	var refused noConnection
	var unsent interface{ SafeToRetry() bool }
	return errors.As(err, &refused) || errors.Is(err, driver.ErrBadConn) ||
		errors.As(err, &unsent) && unsent.SafeToRetry() && !errors.Is(err, context.DeadlineExceeded)
}

// IsFull reports whether the database refused err for want of room on its disk.
func IsFull(err error) bool { return sqlState(err) == pgDiskFull || sqliteCode(err) == sqliteFull }

// IsFailingDisk reports whether err is SQLite's I/O error. A full disk is one
// too where SQLite can't grow its shared memory file.
func IsFailingDisk(err error) bool { return sqliteCode(err) == sqliteIOErr }

// isAway reports whether err says that the database can't be used for now,
// rather than that a statement is wrong.
func isAway(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if state := sqlState(err); state != "" {
		return awayState(state) || pooler(err)
	}
	if code := sqliteCode(err); code != 0 {
		return code == sqliteFull || code == sqliteIOErr
	}
	var broken *net.OpError
	return notSent(err) || errors.As(err, &broken) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, pgconn.ErrConnClosed)
}

// awayState reports whether an SQLSTATE is about the server and not about the
// statement.
func awayState(state string) bool {
	switch state {
	case "08P01", // protocol_violation: a statement sent wrongly
		"53400": // configuration_limit_exceeded: a statement that needs too much
		return false
	case "25006", // read_only_sql_transaction
		"57P01", "57P02", "57P03", "57P05", // stopping, crashed, starting, session ended
		"58000", "58030": // system_error, io_error
		return true
	}
	return strings.HasPrefix(state, "08") || strings.HasPrefix(state, "53") // no connection, out of resources
}

// pooler reports whether a connection pooler in front of Postgres (PgBouncer)
// ended the connection for want of one to the database: it says so with a
// protocol violation too, but a fatal one.
func pooler(err error) bool {
	pg, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pg.Severity == "FATAL" && pg.Code == "08P01"
}

func sqliteCode(err error) int {
	var lite interface{ Code() int }
	if errors.As(err, &lite) {
		return lite.Code() & 0xff
	}
	return 0
}
