package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// RestoreInput is a snapshot to load: the folder of <table>.copy files,
// the tables in load order and the schema version they were taken at.
type RestoreInput struct {
	Dir           string
	Tables        []string
	SchemaVersion int64
	// Force drops the tables already in the database first.
	Force bool
	// Files, unless nil, puts the stored files in place. It runs last, still
	// under the writer claim, so no server starts on a database whose files
	// are not there yet.
	Files func() error
	// Reached, unless nil, hears each step that is done, for tests.
	Reached func(step string)
}

// Restore loads a Snapshot into the database at url: it builds the schema
// the snapshot was taken at, copies the rows in, moves the identity
// sequences past them and runs the remaining migrations. The server must be
// stopped: Restore takes the writer claim a server holds and fails with
// OtherWriterError while one runs. A database that already has tables is
// emptied only with Force; kept is the schema its tables are kept in then. A
// snapshot whose tables are not the schema's is refused before anything
// changes. From the first change until Files is done a table marks the database
// as unfinished, and Open and Snapshot refuse it.
func Restore(ctx context.Context, url string, in RestoreInput) (kept string, err error) {
	schema, err := sqlstore.TablesAt("postgres", in.SchemaVersion)
	if err != nil {
		return "", err
	}
	if err := sameTables(in.Tables, schema); err != nil {
		return "", fmt.Errorf("this backup can't be restored: %w", err)
	}
	st, err := connect(ctx, url)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	release, err := st.claim(ctx)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, release()) }()
	conn, err := connectOne(ctx, url)
	if err != nil {
		return "", fmt.Errorf("connect to postgres: %w", err)
	}
	defer conn.Close(context.WithoutCancel(ctx))
	registerParameters(conn.TypeMap())
	if kept, err = emptyDatabase(ctx, conn, in.Force); err != nil {
		return kept, err
	}
	in.done("old database aside")
	if err := sqlstore.MigrateTo(ctx, st.p.Write, "postgres", in.SchemaVersion); err != nil {
		return kept, err
	}
	in.done("tables made")
	if err := load(ctx, conn, in); err != nil {
		return kept, err
	}
	in.done("rows loaded")
	if err := sqlstore.Migrate(ctx, st.p.Write, "postgres"); err != nil {
		return kept, err
	}
	in.done("database up to date")
	if in.Files != nil {
		if err := in.Files(); err != nil {
			return kept, err
		}
	}
	in.done("files in place")
	return kept, unmark(ctx, conn)
}

func (in RestoreInput) done(step string) {
	if in.Reached != nil {
		in.Reached(step)
	}
}

// connect opens the database without migrating it: the schema is rebuilt
// to the snapshot's version first.
func connect(ctx context.Context, url string) (*Store, error) {
	sdb, err := openDB(url, nil)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := sdb.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("open postgres: %w", err), sdb.Close())
	}
	return newStore(sqlstore.SharedPool(sdb)), nil
}

// claim takes the advisory lock a running server holds, without the event
// sequence check (the events table may not exist yet).
func (s *Store) claim(ctx context.Context) (func() error, error) {
	conn, err := s.p.Write.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("claim database: %w", err)
	}
	var got bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", writerLockKey).Scan(&got); err != nil {
		return nil, errors.Join(err, sqlstore.OtherWriterError(), conn.Close())
	}
	if !got {
		return nil, errors.Join(heldByError(ctx, conn), conn.Close())
	}
	// Closing the connection ends the session, which drops the lock.
	return conn.Close, nil
}

// sameTables checks that a snapshot's tables are exactly the ones the
// schema at its version has: no table missing, none extra, none twice. Table
// names become file names and SQL identifiers, so only known ones pass.
func sameTables(snapshot, schema []string) error {
	known := map[string]bool{}
	for _, t := range schema {
		known[t] = true
	}
	seen := map[string]bool{}
	for _, t := range snapshot {
		if !known[t] {
			return kernel.Conflict("the table %q is not one of Cadenza's", t).
				WithFix("keep your own tables in another schema or database than Cadenza's, then make the backup again")
		}
		if seen[t] {
			return fmt.Errorf("the backup lists table %q twice", t)
		}
		seen[t] = true
	}
	if len(seen) != len(known) {
		return fmt.Errorf("it has %d of the %d tables Cadenza's schema has at its version", len(seen), len(known))
	}
	return nil
}

// BeforeRestoreSchema holds the tables a forced restore replaced. Later
// forced restores keep their own copy in numbered schemas beside it, so a
// retried restore never drops the copy an earlier one kept.
const BeforeRestoreSchema = "cadenza_before_restore"

// beforeRestoreSchema returns the first free schema name for a forced
// restore's safety copy: BeforeRestoreSchema, then BeforeRestoreSchema_1, _2…
func beforeRestoreSchema(ctx context.Context, conn *pgx.Conn) (string, error) {
	for n := 0; ; n++ {
		name := BeforeRestoreSchema
		if n > 0 {
			name = fmt.Sprintf("%s_%d", BeforeRestoreSchema, n)
		}
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)`, name).Scan(&exists); err != nil {
			return "", fmt.Errorf("look for schema %s: %w", name, err)
		}
		if !exists {
			return name, nil
		}
	}
}

// emptyDatabase refuses a database with tables or, when forced, moves them
// into a fresh before-restore schema, which it returns, so a mistaken --force
// can still be undone. They move together or not at all, and with them comes
// the mark that the restore is not finished.
func emptyDatabase(ctx context.Context, conn *pgx.Conn, force bool) (string, error) {
	rows, err := conn.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename <> $1`, unfinishedTable)
	if err != nil {
		return "", err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	if len(tables) > 0 && !force {
		return "", kernel.Conflict("the database already has %d tables", len(tables)).
			WithFix("restore into an empty database, or pass --force to move its tables aside first")
	}
	keepName := ""
	if len(tables) > 0 {
		if keepName, err = beforeRestoreSchema(ctx, conn); err != nil {
			return "", err
		}
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // after Commit it does nothing
	if keepName != "" {
		if err := moveAside(ctx, tx, keepName, tables); err != nil {
			return "", err
		}
	}
	if err := markUnfinished(ctx, tx); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("move the tables aside: %w", err)
	}
	return keepName, nil
}

// moveAside makes the schema keepName and moves tables and the functions there.
func moveAside(ctx context.Context, tx pgx.Tx, keepName string, tables []string) error {
	keep := pgx.Identifier{keepName}.Sanitize()
	if _, err := tx.Exec(ctx, "CREATE SCHEMA "+keep); err != nil {
		return fmt.Errorf("make the schema %s: %w", keepName, err)
	}
	for _, t := range tables {
		if _, err := tx.Exec(ctx, "ALTER TABLE "+pgx.Identifier{t}.Sanitize()+" SET SCHEMA "+keep); err != nil {
			return fmt.Errorf("move table %s aside: %w", t, err)
		}
	}
	return moveFunctions(ctx, tx, keep)
}

// moveFunctions moves the schema's functions (the count triggers') aside
// with the tables, so the migrations can create them again.
func moveFunctions(ctx context.Context, tx pgx.Tx, keep string) error {
	rows, err := tx.Query(ctx, `SELECT p.oid::regprocedure::text FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = current_schema()`)
	if err != nil {
		return err
	}
	funcs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, f := range funcs {
		if _, err := tx.Exec(ctx, "ALTER FUNCTION "+f+" SET SCHEMA "+keep); err != nil {
			return fmt.Errorf("move function %s aside: %w", f, err)
		}
	}
	return nil
}

// load copies every table in, in one transaction, then moves each identity
// past the highest row so new rows get new numbers. The schema's own
// triggers are off while it loads: the rows come with what they computed
// (thread counts), and counting the posts again would double it.
func load(ctx context.Context, conn *pgx.Conn, in RestoreInput) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // after Commit it does nothing
	if err := setTriggers(ctx, tx, in.Tables, "DISABLE"); err != nil {
		return err
	}
	// Migration 71 seeds the clock. Replace that row with the snapshot's
	// committed order, in the same transaction as the pending mentions.
	if slices.Contains(in.Tables, "mention_clock") {
		if _, err := tx.Exec(ctx, "DELETE FROM mention_clock"); err != nil {
			return fmt.Errorf("clear the initial mention clock: %w", err)
		}
	}
	for _, t := range in.Tables {
		if err := copyIn(ctx, tx.Conn(), t, filepath.Join(in.Dir, t+".copy")); err != nil {
			return err
		}
	}
	if err := setTriggers(ctx, tx, in.Tables, "ENABLE"); err != nil {
		return err
	}
	if err := resetIdentities(ctx, tx, in.Tables); err != nil {
		return err
	}
	// With the rows, so that no request for a key is ever open in a restored
	// database. A backup from before that table has none.
	if slices.Contains(in.Tables, "key_requests") {
		if _, err := tx.Exec(ctx, statement("CloseOpenKeyRequests"), sqlstore.KeyRequestsRestored, time.Now().UnixMilli()); err != nil {
			return fmt.Errorf("close the open requests for a key: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, sqlstore.ForgetUpdateSchedule); err != nil {
		return fmt.Errorf("restart the update check's schedule: %w", err)
	}
	return tx.Commit(ctx)
}

// setTriggers turns the user triggers of tables off (DISABLE) or on (ENABLE).
func setTriggers(ctx context.Context, tx pgx.Tx, tables []string, action string) error {
	for _, t := range tables {
		if _, err := tx.Exec(ctx, "ALTER TABLE "+pgx.Identifier{t}.Sanitize()+" "+action+" TRIGGER USER"); err != nil {
			return fmt.Errorf("%s the triggers of %s: %w", strings.ToLower(action), t, err)
		}
	}
	return nil
}

func copyIn(ctx context.Context, conn *pgx.Conn, table, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := conn.PgConn().CopyFrom(ctx, f, "COPY "+pgx.Identifier{table}.Sanitize()+" FROM STDIN"); err != nil {
		return fmt.Errorf("load table %s: %w", table, err)
	}
	return nil
}

// resetIdentities sets each identity or serial column's sequence to the
// column's highest value.
func resetIdentities(ctx context.Context, tx pgx.Tx, tables []string) error {
	rows, err := tx.Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = current_schema() AND (is_identity = 'YES' OR column_default LIKE 'nextval(%')`)
	if err != nil {
		return err
	}
	type col struct{ table, column string }
	cols, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (col, error) {
		var c col
		return c, r.Scan(&c.table, &c.column)
	})
	if err != nil {
		return err
	}
	for _, c := range cols {
		t, k := pgx.Identifier{c.table}.Sanitize(), pgx.Identifier{c.column}.Sanitize()
		q := fmt.Sprintf(`SELECT setval(pg_get_serial_sequence($1, $2), COALESCE(MAX(%s), 1), MAX(%s) IS NOT NULL) FROM %s`, k, k, t)
		if c.table == "events" && c.column == "seq" {
			// A pruned event table can be empty while reply cursors (and
			// their reply rows) retain high event numbers: resume above them.
			notified := ""
			if slices.Contains(tables, "notified_events") {
				notified = ", COALESCE((SELECT MAX(event_seq) FROM notified_events), 0)"
			}
			high := `GREATEST(COALESCE((SELECT MAX(seq) FROM events), 0), COALESCE((SELECT MAX(seq) FROM replies), 0),
    COALESCE((SELECT MAX(acked_seq) FROM session_cursors), 0)` + notified + `)`
			q = `SELECT setval(pg_get_serial_sequence($1, $2), GREATEST(` + high + `, 1), ` + high + ` > 0)`
		}
		if _, err := tx.Exec(ctx, q, c.table, c.column); err != nil {
			return fmt.Errorf("reset the sequence of %s.%s: %w", c.table, c.column, err)
		}
	}
	return nil
}
