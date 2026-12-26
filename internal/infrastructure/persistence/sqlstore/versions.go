package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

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

// tableChange finds the statements of a schema file that add, drop or rename a
// table; sqlComment what they are not looked for in.
var (
	tableChange = regexp.MustCompile(`(?i)\b(CREATE|DROP)\s+TABLE\s+(?:IF\s+(?:NOT\s+)?EXISTS\s+)?(\w+)|\bALTER\s+TABLE\s+(\w+)\s+RENAME\s+TO\s+(\w+)`)
	sqlComment  = regexp.MustCompile(`--[^\n]*`)
)

// TablesAt names the tables the engine's schema has at version, sorted and
// without schema_migrations. It reads the schema files, so a backup can be
// checked without a database to build the schema in.
func TablesAt(engine string, version int64) ([]string, error) {
	ms, err := migrations(schemaFS, engine)
	if err != nil {
		return nil, err
	}
	tables := map[string]bool{}
	for _, m := range ms {
		if m.version > version {
			break
		}
		for _, c := range tableChange.FindAllSubmatch(sqlComment.ReplaceAll(m.body, nil), -1) {
			switch {
			case len(c[3]) > 0:
				delete(tables, string(c[3]))
				tables[string(c[4])] = true
			case strings.EqualFold(string(c[1]), "drop"):
				delete(tables, string(c[2]))
			default:
				tables[string(c[2])] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(tables)), nil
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
