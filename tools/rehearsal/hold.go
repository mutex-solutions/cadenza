package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Stopping the upgrade inside a migration, whichever migrations there are:
// the database itself waits there, so the server can be killed at a place
// that is known and not hit by luck.

// Where in a migration's transaction the database waits.
type moment string

const (
	firstChange moment = "at its first change"
	beforeEnd   moment = "with everything done and nothing kept yet"
	justAfter   moment = "just after it was kept"
)

// holdKey is the advisory lock both triggers wait for.
const holdKey = 7034

// holdStatements make PostgreSQL wait in one migration while the rehearsal has holdKey.
func holdStatements(version, before int64, at moment) []string {
	if at == beforeEnd {
		return []string{
			fmt.Sprintf(`CREATE FUNCTION rehearsal_hold() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN PERFORM pg_advisory_xact_lock_shared(%d); RETURN NEW; END $$`, holdKey),
			fmt.Sprintf(`CREATE TRIGGER rehearsal_hold BEFORE INSERT ON schema_migrations FOR EACH ROW WHEN (NEW.version = %d)
EXECUTE FUNCTION rehearsal_hold()`, version),
		}
	}
	return []string{
		fmt.Sprintf(`CREATE FUNCTION rehearsal_first() RETURNS event_trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM schema_migrations WHERE version = %d) AND NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version = %d)
     AND EXISTS (SELECT 1 FROM pg_event_trigger_ddl_commands() WHERE object_identity NOT LIKE '%%schema_migrations%%') THEN
    PERFORM pg_advisory_xact_lock_shared(%d);
  END IF;
END $$`, before, version, holdKey),
		`CREATE EVENT TRIGGER rehearsal_first ON ddl_command_end EXECUTE FUNCTION rehearsal_first()`,
	}
}

// endless makes SQLite count for ever in one migration, until the server is
// killed: with everything done, or at the first row the migration writes in one
// of these tables. SQLite says nothing when the shape of a table changes.
func endless(version, before int64, at moment, tables []string) []string {
	out := []string{`CREATE VIEW rehearsal_endless AS WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n) SELECT count(*) AS n FROM n`}
	hold := `BEGIN SELECT (SELECT n FROM rehearsal_endless); END`
	if at == beforeEnd {
		return append(out, fmt.Sprintf(`CREATE TRIGGER rehearsal_hold BEFORE INSERT ON schema_migrations WHEN NEW.version = %d %s`, version, hold))
	}
	for _, t := range tables {
		for _, change := range []string{"INSERT", "UPDATE", "DELETE"} {
			out = append(out, fmt.Sprintf(`CREATE TRIGGER "rehearsal_%s_%s" BEFORE %s ON "%s" WHEN (SELECT max(version) FROM schema_migrations) = %d %s`, change, t, change, t, before, hold))
		}
	}
	return out
}

// endEndless takes what endless made out again.
func (s site) endEndless(ctx context.Context) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	defer db.Close()
	drop, err := column(ctx, db, `SELECT 'DROP ' || type || ' "' || name || '"' FROM sqlite_master WHERE name LIKE 'rehearsal%' AND type IN ('trigger', 'view') ORDER BY type`)
	if err != nil {
		return err
	}
	return execAll(ctx, db, drop)
}

// writing says if somebody else writes in the SQLite database now.
func writing(ctx context.Context, conn *sql.Conn) bool {
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return true
	}
	_, _ = conn.ExecContext(ctx, `ROLLBACK`)
	return false
}

// timerStatements write down how long each migration takes.
func timerStatements() []string {
	return []string{
		`CREATE TABLE rehearsal_times (version BIGINT, ms DOUBLE PRECISION)`,
		`CREATE FUNCTION rehearsal_time() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$
BEGIN INSERT INTO rehearsal_times VALUES (NEW.version, extract(epoch FROM clock_timestamp() - now()) * 1000); RETURN NEW; END $$`,
		`CREATE TRIGGER rehearsal_time BEFORE INSERT ON schema_migrations FOR EACH ROW EXECUTE FUNCTION rehearsal_time()`,
	}
}

var errNeverHeld = errors.New("the migration was never held")

// lock is the rehearsal's own hold on holdKey.
type lock struct {
	db   *sql.DB
	conn *sql.Conn
}

func takeLock(ctx context.Context, s site) (*lock, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	l := &lock{db: db, conn: conn}
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, holdKey); err != nil {
		l.release()
		return nil, err
	}
	return l, nil
}

// queued returns once a lock like this one waits.
func (l *lock) queued(ctx context.Context, like string) error {
	for {
		var n int
		if err := l.db.QueryRowContext(ctx, `SELECT count(*) FROM pg_locks WHERE `+like).Scan(&n); err != nil || n > 0 {
			return err
		}
		time.Sleep(poll)
	}
}

func (l *lock) release() {
	l.conn.Close()
	l.db.Close()
}

// waited returns once a session waits for the lock, or errNeverHeld when
// over says the start is past the place.
func (l *lock) waited(ctx context.Context, over func() bool) error {
	for {
		var n int
		err := l.db.QueryRowContext(ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted AND objid = $1
AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, holdKey).Scan(&n)
		switch {
		case err != nil:
			return err
		case n > 0:
			return nil
		case over():
			return errNeverHeld
		}
		time.Sleep(poll)
	}
}
