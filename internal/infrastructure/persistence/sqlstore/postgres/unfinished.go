package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// unfinishedTable stands in the database from a restore's first change until
// everything is in place. It is in the database because that may be on another
// machine than the restore, whose own folder may be gone after it.
const unfinishedTable = "cadenza_restore_not_finished"

const unfinishedQuery = `SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = current_schema() AND tablename = '` + unfinishedTable + `')`

// refuseUnfinished turns what unfinishedQuery answered into an error.
func refuseUnfinished(unfinished bool, err error) error {
	if err != nil {
		return fmt.Errorf("look for an unfinished restore: %w", err)
	}
	if unfinished {
		return sqlstore.RestoreUnfinishedError()
	}
	return nil
}

func markUnfinished(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS "+unfinishedTable+" (note text)"); err != nil {
		return fmt.Errorf("note that the restore is not finished: %w", err)
	}
	return nil
}

func unmark(ctx context.Context, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, "DROP TABLE "+unfinishedTable); err != nil {
		return fmt.Errorf("everything is restored, but the note that it is not can't be removed: %w", err)
	}
	return nil
}
