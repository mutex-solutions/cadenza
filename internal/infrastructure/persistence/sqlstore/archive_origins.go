// Where an artifact opened from a file came from is a setting
// ("file_origin:<account id>:<artifact id>"), which no archive table carries:
// an export writes it as rows of its own, and an import stores them again
// under the account it imports into.

package sqlstore

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

const originPrefix = "file_origin:"

// exportOrigins passes the origin of each artifact the owner still has.
func exportOrigins(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, emit func(string, account.Row) error) error {
	rows, err := q.QueryContext(ctx, "SELECT t.id, s.value FROM threads t JOIN settings s ON s.key = '"+originPrefix+"' || t.owner_id || ':' || t.id"+
		" WHERE t.owner_id = "+placeholder(d, 1), string(owner))
	if err != nil {
		return kernel.Internal(err, "export %s", account.OriginsTable)
	}
	defer rows.Close()
	for rows.Next() {
		var id, origin string
		if err := rows.Scan(&id, &origin); err != nil {
			return kernel.Internal(err, "export %s", account.OriginsTable)
		}
		if err := emit(account.OriginsTable, account.Row{"artifact_id": id, "origin": origin}); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return kernel.Internal(err, "export %s", account.OriginsTable)
	}
	return nil
}

func importOrigins(ctx context.Context, in importTarget, rows []account.Row) error {
	q := "INSERT INTO settings (key, value) VALUES (" + placeholder(in.d, 1) + ", " + placeholder(in.d, 2) + ")" + //nolint:gosec // only placeholders are concatenated
		" ON CONFLICT (key) DO UPDATE SET value = excluded.value"
	for _, r := range rows {
		if _, err := in.tx.ExecContext(ctx, q, originPrefix+string(in.owner)+":"+text(r, "artifact_id"), text(r, "origin")); err != nil {
			return kernel.Internal(err, "import %s", account.OriginsTable)
		}
	}
	return nil
}
