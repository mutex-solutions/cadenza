package postgres

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An id another import takes, or takes and deletes, before this one can write
// it is refused as one that was there from the start.
func TestImportWaitsForID(t *testing.T) {
	for name, gone := range map[string]bool{"kept": false, "deleted": true} {
		t.Run(name, func(t *testing.T) {
			ctx, s := context.Background(), openEmpty(t)
			storetest.ImportWaitsForID(t, s, gone, func(first kernel.OwnerID, tables []account.Table, gone string) func() {
				tx, err := s.p.Write.BeginTx(ctx, nil)
				must(t, err)
				t.Cleanup(func() { _ = tx.Rollback() })
				must(t, sqlstore.ImportRows(ctx, tx, dialect, first, tables, 1))
				if gone != "" {
					_, err = tx.ExecContext(ctx, `DELETE FROM threads WHERE id = $1`, gone)
					must(t, err)
					_, err = tx.ExecContext(ctx, `INSERT INTO deleted_artifacts (owner_id, artifact_id, kind, deleted_at) VALUES ($1, $2, 'upload', 1)`, string(first), gone)
					must(t, err)
				}
				return func() { must(t, tx.Commit()) }
			}, func() { waitForLockWait(ctx, t, s) })
		})
	}
}
