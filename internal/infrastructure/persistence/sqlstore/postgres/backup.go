package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// migrationsTable is the schema's own record, rebuilt by the migrations on
// restore rather than copied.
const migrationsTable = "schema_migrations"

// Snapshot writes every table of the database at url to dir as
// <table>.copy (COPY's text format), all read in one repeatable-read,
// read-only transaction, so the copy is consistent while a server writes.
// It takes no writer claim and changes nothing. It returns the schema
// version, the tables in an order they can be loaded in, and the distinct
// SHA-256 hashes the files table references. A database with tables that are
// not Cadenza's is refused: no restore would take the copy. So is one a later
// version updated.
func Snapshot(ctx context.Context, url, dir string, fingerprint ...*string) (int64, []string, []string, error) {
	conn, err := connectOne(ctx, url)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("connect to postgres: %w", err)
	}
	defer conn.Close(context.WithoutCancel(ctx))
	registerParameters(conn.TypeMap())
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return 0, nil, nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // read-only; nothing to undo
	var unfinished bool
	err = tx.QueryRow(ctx, unfinishedQuery).Scan(&unfinished)
	if err := refuseUnfinished(unfinished, err); err != nil {
		return 0, nil, nil, err
	}
	var version int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return 0, nil, nil, fmt.Errorf("read the schema version: %w", err)
	}
	if err := sqlstore.RefuseLater("postgres", version); err != nil {
		return 0, nil, nil, err
	}
	if len(fingerprint) > 0 {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(value),'') FROM settings WHERE key='secret_key_fingerprint'`).Scan(fingerprint[0]); err != nil {
			return 0, nil, nil, err
		}
	}
	tables, err := loadOrder(ctx, tx)
	if err != nil {
		return 0, nil, nil, err
	}
	if err := checkTables(tables, version); err != nil {
		return 0, nil, nil, err
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT sha256 FROM files WHERE sha256 <> '' ORDER BY sha256`)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("list referenced files: %w", err)
	}
	refs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, nil, nil, fmt.Errorf("list referenced files: %w", err)
	}
	for _, t := range tables {
		if err := copyOut(ctx, tx.Conn(), t, filepath.Join(dir, t+".copy")); err != nil {
			return 0, nil, nil, err
		}
	}
	return version, tables, refs, nil
}

// checkTables is sameTables against the schema at version.
func checkTables(tables []string, version int64) error {
	schema, err := sqlstore.TablesAt("postgres", version)
	if err != nil {
		return err
	}
	if err := sameTables(tables, schema); err != nil {
		return fmt.Errorf("this database can't be backed up: %w", err)
	}
	return nil
}

func copyOut(ctx context.Context, conn *pgx.Conn, table, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // a snapshot file the run creates in its own work folder
	if err != nil {
		return err
	}
	_, err = conn.PgConn().CopyTo(ctx, f, "COPY "+pgx.Identifier{table}.Sanitize()+" TO STDOUT")
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("copy table %s: %w", table, err)
	}
	return nil
}

// loadOrder lists the schema's tables (without schema_migrations) so that a
// table comes after every table its foreign keys point to.
func loadOrder(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename <> $1 ORDER BY tablename`, migrationsTable)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	// Plain names from pg_class, the same pg_tables lists: regclass text
	// would quote some names ("Child") and qualify others (other.t).
	rows, err = tx.Query(ctx, `SELECT child.relname, parent.relname FROM pg_constraint c
		JOIN pg_class child ON child.oid = c.conrelid JOIN pg_class parent ON parent.oid = c.confrelid
		JOIN pg_namespace n ON n.oid = c.connamespace WHERE c.contype = 'f' AND n.nspname = current_schema()`)
	if err != nil {
		return nil, err
	}
	deps := map[string][]string{}
	var from, to string
	_, err = pgx.ForEachRow(rows, []any{&from, &to}, func() error {
		if from != to { // a table pointing at itself loads in its own order
			deps[from] = append(deps[from], to)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list foreign keys: %w", err)
	}
	return sortByDeps(tables, deps), nil
}

// sortByDeps orders tables so each comes after the tables it depends on;
// tables keep their given order otherwise.
func sortByDeps(tables []string, deps map[string][]string) []string {
	done := map[string]bool{}
	var out []string
	var visit func(t string, seen map[string]bool)
	visit = func(t string, seen map[string]bool) {
		if done[t] || seen[t] {
			return
		}
		seen[t] = true
		for _, d := range deps[t] {
			visit(d, seen)
		}
		done[t] = true
		out = append(out, t)
	}
	for _, t := range tables {
		visit(t, map[string]bool{})
	}
	return out
}
