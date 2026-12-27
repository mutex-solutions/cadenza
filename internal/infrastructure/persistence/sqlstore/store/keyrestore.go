package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
)

// CloseRestoredKeyRequests closes the open requests for a key in a SQLite
// database that is being restored: who asked is gone.
func CloseRestoredKeyRequests(ctx context.Context, d *sql.DB) error {
	at := sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true}
	if _, err := db.New(d).CloseOpenKeyRequests(ctx, db.CloseOpenKeyRequestsParams{Result: sqlstore.KeyRequestsRestored, ClosedAt: at}); err != nil {
		return fmt.Errorf("close the open requests for a key: %w", err)
	}
	return nil
}
