// Two starts on one PostgreSQL database: a server that was killed may leave a
// transaction that PostgreSQL still finishes when the next one starts.

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// stepWait is how long a start waits for another connection that is changing
// schema_migrations: longer than PostgreSQL takes to end the session of a
// server that is gone, and not for ever for a transaction somebody forgot.
const stepWait = 3 * time.Minute

// Postgres SQLSTATEs, beside a unique violation, for making a table that
// another transaction made meanwhile.
const (
	pgDuplicateTable  = "42P07"
	pgDuplicateObject = "42710"
)

const createSteps = `CREATE TABLE IF NOT EXISTS schema_migrations (version BIGINT PRIMARY KEY)`

// stepsDone makes the table of the steps when there is none and reads which
// are done. PostgreSQL's IF NOT EXISTS doesn't see a table another transaction
// is making: it waits for that one and then fails, so it is asked once more.
func stepsDone(ctx context.Context, db *sql.DB, engine string, wait time.Duration) (map[int64]bool, error) {
	var done map[int64]bool
	read := func(q execQuerier) (err error) {
		if _, err := q.ExecContext(ctx, createSteps); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		if done, err = readSteps(ctx, q); err != nil {
			return fmt.Errorf("read the schema version: %w", err)
		}
		return nil
	}
	if engine != "postgres" {
		err := read(db)
		return done, err
	}
	bounded := func() error {
		return waiting(ctx, db, wait, func(tx *sql.Tx) error { return read(tx) }, func(*sql.Tx) error { return nil })
	}
	err := bounded()
	if code := sqlState(err); code == pgUniqueViolation || code == pgDuplicateTable || code == pgDuplicateObject {
		err = bounded()
	}
	return done, err
}

// execQuerier is a *sql.DB or a *sql.Tx.
type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func readSteps(ctx context.Context, q execQuerier) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	done := map[int64]bool{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		done[v] = true
	}
	return done, rows.Err()
}

// alone runs fn in a transaction that no other start's step runs beside, so
// what fn reads of the steps stays true until it is kept. The lock is on the
// table itself, which every version writes a step to, so it also waits for a
// step of an older server. Reading the table goes on meanwhile. SQLite needs
// no lock.
//
// An older server changes its tables first and writes to this one last. Met in
// between, the two wait for each other until PostgreSQL ends one of them: fn
// then runs once more, in a new transaction, so it has to ask again what is
// done.
func alone(ctx context.Context, db *sql.DB, engine string, wait time.Duration, fn func(*sql.Tx) error) error {
	if engine != "postgres" {
		return inTx(ctx, db, fn)
	}
	once := func() error {
		return waiting(ctx, db, wait, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `LOCK TABLE schema_migrations IN SHARE ROW EXCLUSIVE MODE`)
			return err
		}, fn)
	}
	err := once()
	if sqlState(err) == pgDeadlock {
		err = once()
	}
	return err
}

// waiting runs first, in which a statement waits for other transactions no
// longer than wait, and then fn in the same PostgreSQL transaction. fn has the
// lock_timeout the connection came with.
func waiting(ctx context.Context, db *sql.DB, wait time.Duration, first, fn func(*sql.Tx) error) error {
	late := false
	err := inTx(ctx, db, func(tx *sql.Tx) error {
		// SHOW and SET don't take a snapshot. At repeatable read a SELECT
		// before LOCK would hide the step committed while we waited.
		var own string
		if err := tx.QueryRowContext(ctx, `SHOW lock_timeout`).Scan(&own); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = %d`, wait.Milliseconds())); err != nil {
			return err
		}
		if err := first(tx); err != nil {
			late = sqlState(err) == pgLockNotAvailable
			return err
		}
		if _, err := tx.ExecContext(ctx, `SELECT set_config('lock_timeout', $1, true)`, own); err != nil {
			return err
		}
		return fn(tx)
	})
	if late {
		return stepsHeld(ctx, db, wait, err)
	}
	return err
}

func inTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback() // err says what went wrong
		return err
	}
	return tx.Commit()
}

// stepsHeld is the refusal after a wait, with the connection that has the
// table when PostgreSQL shows it.
func stepsHeld(ctx context.Context, db *sql.DB, wait time.Duration, cause error) error {
	holder, end := "another connection", "pg_stat_activity shows it"
	var pid int32
	var known string
	if err := db.QueryRowContext(ctx, `SELECT l.pid, concat_ws(', ', 'backend pid ' || l.pid, 'application ' || nullif(a.application_name, ''),
  'client ' || host(a.client_addr), 'state ' || a.state || ' for ' || date_trunc('second', now() - a.state_change))
FROM pg_locks l LEFT JOIN pg_stat_activity a ON a.pid = l.pid
WHERE l.granted AND l.relation = to_regclass('schema_migrations') AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
  AND l.mode IN ('RowExclusiveLock', 'ShareUpdateExclusiveLock', 'ShareLock', 'ShareRowExclusiveLock', 'ExclusiveLock', 'AccessExclusiveLock')
ORDER BY a.xact_start LIMIT 1`).Scan(&pid, &known); err == nil {
		holder, end = "another connection ("+known+")", fmt.Sprintf("as a last resort end its connection with: SELECT pg_terminate_backend(%d)", pid)
	}
	e := kernel.Conflict("the database can't be updated: %s has had an open transaction on the table schema_migrations for more than %s", holder, wait).
		WithFix("finish that transaction, then start cadenza-server again; %s", end)
	e.Err = cause
	return e
}

// sqlState is the code of a Postgres error, "" for any other.
func sqlState(err error) string {
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) {
		return pg.SQLState()
	}
	return ""
}
