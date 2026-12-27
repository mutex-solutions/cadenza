package sqlstore

import (
	"context"
	"database/sql"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// CopyRecords reads the owner's files and the deletion marks together. Like
// KeepFiles, split long IN lists to stay within both engines' parameter limits.
func CopyRecords(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, hashes []string) (map[string]files.CopyRecord, error) {
	out := make(map[string]files.CopyRecord, len(hashes))
	for batch := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(hashes))), lockBatch) {
		args := []any{string(owner)}
		query := `-- name: CopyRecords :many
SELECT f.sha256, f.size, f.type, f.name, f.created_at, p.sha256 IS NOT NULL
FROM files f LEFT JOIN pending_file_deletions p ON p.sha256 = f.sha256
WHERE f.owner_id = ` + placeholder(d, 1) + ` AND f.sha256 IN (` + marks(d, &args, batch) + `)`
		err := eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
			var r files.CopyRecord
			var at int64
			if err := rows.Scan(&r.SHA256, &r.Size, &r.Type, &r.Name, &at, &r.Pending); err != nil {
				return err
			}
			r.Owner, r.CreatedAt = owner, kernel.FromMillis(at)
			out[r.SHA256] = r
			return nil
		})
		if err != nil {
			return nil, kernel.Internal(err, "read file")
		}
	}
	return out, nil
}
