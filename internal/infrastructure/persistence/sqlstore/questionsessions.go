package sqlstore

import (
	"context"
	"database/sql"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// QuestionSessions finds the machines' sessions for one send (at most 200
// answers and a review). The questions themselves are read under lock.
func QuestionSessions(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	b := sqlBuilder{d: d}
	query := `-- name: QuestionSessions :many
SELECT id, session_id FROM questions WHERE owner_id = ` + b.arg(string(owner)) + ` AND id IN (` + b.list(ids) + `)`
	out := make(map[string]string, len(ids))
	err := eachRow(ctx, q, b.finish(query), b.args, func(rows *sql.Rows) error {
		var id, session string
		if err := rows.Scan(&id, &session); err != nil {
			return err
		}
		out[id] = session
		return nil
	})
	if err != nil {
		return nil, kernel.Internal(err, "read question sessions")
	}
	return out, nil
}
