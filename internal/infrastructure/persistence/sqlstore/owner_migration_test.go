package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 24 marks an owner with no password as made by email setup (a
// build of it ran before the column existed) and leaves a password owner
// on the v0.1 path.
func TestOwnerEmailSetupMigrationBackfills(t *testing.T) {
	eachEngine(t, "cadenza_owner_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 23); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO owners (id, password_hash, created_at) VALUES ('o_email', '', 0), ('o_pw', 'argon2id$x', 0)`); err != nil {
			t.Fatal(err)
		}
		if err := MigrateTo(ctx, d, engine, 24); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]int64{"o_email": 1, "o_pw": 0} {
			var got int64
			if err := d.QueryRowContext(ctx, rebind(engine, `SELECT email_setup FROM owners WHERE id = ?`), id).Scan(&got); err != nil || got != want {
				t.Fatalf("%s: email_setup %d, %v; want %d", id, got, err, want)
			}
		}
	})
}
