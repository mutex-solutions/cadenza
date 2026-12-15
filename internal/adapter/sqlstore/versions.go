package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// MigrateTo applies the engine's schema files up to and including version
// last, and no further. A restore rebuilds the schema a backup was taken
// at, loads its rows, then migrates the rest of the way.
func MigrateTo(ctx context.Context, db *sql.DB, engine string, last int64) error {
	return migrateTo(ctx, db, engine, last)
}

// LatestVersion is the newest schema version this build knows for engine.
func LatestVersion(engine string) (int64, error) {
	files, err := fs.Glob(schemaFS, "schema/"+engine+"/*.sql")
	if err != nil || len(files) == 0 {
		return 0, fmt.Errorf("no schema files for engine %q", engine)
	}
	var latest int64
	for _, f := range files {
		base := f[strings.LastIndex(f, "/")+1:]
		v, err := strconv.ParseInt(strings.SplitN(base, "_", 2)[0], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("schema file %s must start with a number", base)
		}
		latest = max(latest, v)
	}
	return latest, nil
}

// SchemaVersion is the newest migration applied to the database: q is a
// *sql.DB or a *sql.Tx.
func SchemaVersion(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) (int64, error) {
	var v sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("read the schema version: %w", err)
	}
	return v.Int64, nil
}
