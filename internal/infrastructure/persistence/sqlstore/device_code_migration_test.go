package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 28 cancels all but the newest live request with a code, so the
// unique index on live codes can be built, and leaves answered ones alone.
func TestDeviceCodeMigrationKeepsTheNewestLiveRequest(t *testing.T) {
	eachEngine(t, "cadenza_device_code_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 27); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO device_requests (id, code, secret_hash, name, status, created_at, expires_at) VALUES
			('old', 'AAA-AAA', 'h', 'n', 'pending', 1, 9), ('new', 'AAA-AAA', 'h', 'n', 'approved', 2, 9),
			('done', 'AAA-AAA', 'h', 'n', 'claimed', 3, 9), ('other', 'BBB-BBB', 'h', 'n', 'pending', 1, 9)`); err != nil {
			t.Fatal(err)
		}
		if err := MigrateTo(ctx, d, engine, 28); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]string{"old": "cancelled", "new": "approved", "done": "claimed", "other": "pending"} {
			var got string
			if err := d.QueryRowContext(ctx, rebind(engine, `SELECT status FROM device_requests WHERE id = ?`), id).Scan(&got); err != nil || got != want {
				t.Fatalf("%s: status %q, %v; want %q", id, got, err, want)
			}
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO device_requests (id, code, secret_hash, name, status, created_at, expires_at)
			VALUES ('dup', 'BBB-BBB', 'h', 'n', 'pending', 4, 9)`); err == nil {
			t.Fatal("a second live request with code BBB-BBB was stored")
		}
	})
}
