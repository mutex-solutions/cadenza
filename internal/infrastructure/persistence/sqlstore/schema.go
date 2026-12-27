package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

//go:embed schema
var schemaFS embed.FS

// Migrate applies the engine's schema files that have not run yet, in
// version order, each in its own transaction. Engine is "sqlite" or "postgres".
func Migrate(ctx context.Context, db *sql.DB, engine string) error {
	return MigrateTo(ctx, db, engine, math.MaxInt64)
}

// MigrateTo is Migrate stopping after schema version last. A restore
// rebuilds the schema a backup was taken at, loads its rows, then migrates
// the rest of the way; upgrade tests build an older schema the same way.
func MigrateTo(ctx context.Context, db *sql.DB, engine string, last int64) error {
	ms, err := migrations(schemaFS, engine)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version BIGINT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	current, err := SchemaVersion(ctx, db)
	if err != nil {
		return err
	}
	if err := RefuseLater(engine, current); err != nil {
		return err
	}
	for _, m := range ms {
		if m.version > last {
			return nil
		}
		if err := apply(ctx, db, engine, m); err != nil {
			return err
		}
	}
	return nil
}

// RefuseLater fails when current, a database's schema version, is newer than
// this build knows: a later version updated the database, so this one neither
// runs on it nor backs it up.
func RefuseLater(engine string, current int64) error {
	latest, err := LatestVersion(engine)
	if err != nil || current <= latest {
		return err
	}
	return kernel.Conflict("the %s database is at schema version %d, newer than this cadenza-server supports (%d)", engine, current, latest).
		WithFix("upgrade cadenza-server to the release that migrated it, or restore a backup taken by this release")
}

type migration struct {
	version int64
	name    string
	body    []byte
}

// migrations reads an engine's schema files in version order. Two files with
// the same version (two branches that both added one) fail loudly: only one
// of them would ever run.
func migrations(fsys fs.FS, engine string) ([]migration, error) {
	files, err := fs.Glob(fsys, "schema/"+engine+"/*.sql")
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("no schema files for engine %q", engine)
	}
	seen := map[int64]string{}
	out := make([]migration, 0, len(files))
	for _, f := range files {
		base := f[strings.LastIndex(f, "/")+1:]
		v, err := strconv.ParseInt(strings.SplitN(base, "_", 2)[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("schema file %s must start with a number", base)
		}
		if prev, ok := seen[v]; ok {
			return nil, fmt.Errorf("schema files %s and %s have the same version %d: renumber one", prev, base, v)
		}
		seen[v] = base
		body, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: base, body: body})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

func apply(ctx context.Context, db *sql.DB, engine string, m migration) error {
	var n int
	if err := db.QueryRowContext(ctx, rebind(engine, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`), m.version).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		if m.version == mentionRules {
			return renewMentionRules(ctx, db, engine, m)
		}
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := run(ctx, tx, engine, m); err != nil {
		tx.Rollback()
		return fmt.Errorf("apply %s: %w", m.name, err)
	}
	if _, err := tx.ExecContext(ctx, rebind(engine, `INSERT INTO schema_migrations (version) VALUES (?)`), m.version); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// run is a migration's Go step, if it has one, and its file.
func run(ctx context.Context, tx *sql.Tx, engine string, m migration) error {
	_, name, _ := strings.Cut(m.name, "_")
	if step := goSteps[name]; step != nil {
		if err := step(ctx, tx, engine); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, string(m.body))
	return err
}

// SchemaDigest is a short hash of every schema file of every engine. It
// changes whenever a migration is added or edited, so caches of built
// databases (the benchmark data set) can be keyed on it.
func SchemaDigest() (string, error) {
	files, err := fs.Glob(schemaFS, "schema/*/*.sql")
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		body, err := schemaFS.ReadFile(f)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %d\n", f, len(body))
		h.Write(body)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

func rebind(engine, q string) string {
	if engine != "postgres" {
		return q
	}
	return strings.Replace(q, "?", "$1", 1)
}

// Settings is a small key-value store for server secrets and keys that are
// generated on first start (Web Push keys, link-signing secret).
type Settings interface {
	GetSetting(ctx context.Context, key string) (string, error) // NotFound if unset
	SetSetting(ctx context.Context, key, value string) error
}
