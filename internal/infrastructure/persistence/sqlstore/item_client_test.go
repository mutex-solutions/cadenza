package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Artifacts and drafts made before they kept their client have none, on both
// engines, and new ones keep the one they are given.
func TestItemsKeepTheirClient(t *testing.T) {
	eachEngine(t, "cadenza_item_client_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		exec := func(q string) {
			t.Helper()
			if _, err := d.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		if err := MigrateTo(ctx, d, engine, 30); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at)
		 VALUES ('t_old', 'o', '', '', 'a', 'open', 1, 0, 0)`)
		exec(`INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at)
		 VALUES ('d_old', 'o', '', 'a', '', '[]', 0, 0)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, client_id, client_name)
		 VALUES ('t_new', 'o', '', '', 'a', 'open', 1, 0, 0, 'sd_1', 'Pixel 9')`)
		exec(`INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, client_id, client_name)
		 VALUES ('d_new', 'o', '', 'a', '', '[]', 0, 0, 'sd_1', 'Pixel 9')`)
		for q, want := range map[string]string{
			`SELECT client_id || '/' || client_name FROM threads WHERE id = 't_old'`: "/",
			`SELECT client_id || '/' || client_name FROM threads WHERE id = 't_new'`: "sd_1/Pixel 9",
			`SELECT client_id || '/' || client_name FROM drafts WHERE id = 'd_old'`:  "/",
			`SELECT client_id || '/' || client_name FROM drafts WHERE id = 'd_new'`:  "sd_1/Pixel 9",
		} {
			var got string
			if err := d.QueryRowContext(ctx, q).Scan(&got); err != nil || got != want {
				t.Fatalf("%s: %q %v, want %q", q, got, err, want)
			}
		}
	})
}
