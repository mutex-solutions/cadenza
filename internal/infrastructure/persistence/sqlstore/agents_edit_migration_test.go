package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 55 adds what agents may edit without asking. An account that
// chose a level before it keeps the level and gets "own": nothing opens up.
func TestAgentsEditMigrationKeepsOwnWork(t *testing.T) {
	eachEngine(t, "cadenza_agents_edit_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 42); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO access_levels (owner_id, level, updated_at) VALUES ('o_1', 3, 1)`); err != nil {
			t.Fatal(err)
		}
		if err := MigrateTo(ctx, d, engine, 55); err != nil {
			t.Fatal(err)
		}
		var level int64
		var edit string
		if err := d.QueryRowContext(ctx, `SELECT level, agents_edit FROM access_levels WHERE owner_id = 'o_1'`).Scan(&level, &edit); err != nil {
			t.Fatal(err)
		}
		if level != 3 || edit != "own" {
			t.Fatalf("after the migration: level %d, agents_edit %q", level, edit)
		}
	})
}
