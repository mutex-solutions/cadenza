package store

import (
	"context"
	"database/sql"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// A transaction can take locks and read without changing anything. Keep its
// changes local until the writer fence and commit both succeed.
type changingTx struct {
	*sql.Tx
	changed bool
}

func (tx *changingTx) mark() { tx.changed = true }

func (tx *changingTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	res, err := tx.Tx.ExecContext(ctx, query, args...)
	if err == nil && !tx.changed && sqlstore.ChangedRows(query, res) {
		tx.mark()
	}
	return res, err
}

// RETURNING bypasses ExecContext. Only the caller that read the rows knows
// whether the statement finished and returned at least one changed row.
func (r *repo) returned(err error, rows int) {
	if err == nil && rows > 0 && r.wrote != nil {
		r.wrote()
	}
}
