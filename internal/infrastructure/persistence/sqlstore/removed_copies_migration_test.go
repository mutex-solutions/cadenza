package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 38 changes no copy: what was removed before the upgrade keeps the
// time of its removal, which the sweep counts from.
func TestRemovedCopiesMigrationKeepsRemovalTimes(t *testing.T) {
	eachEngine(t, "cadenza_removed_copies_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 36); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at, removed_at)
VALUES ('c_live', 'o', 'a', 'public', '{"title":"x"}', '{}', '', '', 1, 1, NULL), ('c_old', 'o', 'b', 'public', '{"title":"x"}', '{}', '', '', 1, 1, 5)`); err != nil {
			t.Fatal(err)
		}
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var id string
		var removed int64
		err := d.QueryRowContext(ctx, `SELECT id, removed_at FROM copies WHERE removed_at IS NOT NULL AND content = '{"title":"x"}'`).Scan(&id, &removed)
		if err != nil || id != "c_old" || removed != 5 {
			t.Fatalf("removed copy after the upgrade: %q at %d, %v", id, removed, err)
		}
	})
}
