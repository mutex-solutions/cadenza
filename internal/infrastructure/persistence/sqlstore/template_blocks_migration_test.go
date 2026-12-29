package sqlstore

import (
	"database/sql"
	"testing"
)

// The upgrade changes nothing about a template of before: its source stays,
// and it names no block versions yet.
func TestTemplateBlocksMigration(t *testing.T) {
	eachEngine(t, "cadenza_template_blocks_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 76); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO templates (owner_id, name, version, source, definition, created_at) VALUES ('o_1', 'day-report', 1, 'agent', '{}', 1)`)
		if err := MigrateTo(t.Context(), d, engine, 78); err != nil {
			t.Fatal(err)
		}
		var source, blocks string
		if err := d.QueryRowContext(t.Context(), `SELECT source, blocks FROM templates`).Scan(&source, &blocks); err != nil {
			t.Fatal(err)
		}
		if source != "agent" || blocks != "" {
			t.Fatalf("after the upgrade: source %q, blocks %q", source, blocks)
		}
	})
}

// Two branches may add migrations in another order than their numbers: one
// with a lower number still runs on a database that has the higher one.
func TestALowerMigrationThatArrivesLaterRuns(t *testing.T) {
	eachEngine(t, "cadenza_late_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		const late = 76
		if err := MigrateTo(t.Context(), d, engine, late-1); err != nil {
			t.Fatal(err)
		}
		ms, err := migrations(schemaFS, engine)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			if m.version > late {
				if err := apply(t.Context(), d, engine, m, false, stepWait); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := d.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM catalog_heads`).Scan(&n); err != nil {
			t.Fatalf("migration %d didn't run: %v", late, err)
		}
	})
}
