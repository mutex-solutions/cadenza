package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// An upload asked for before grants named their session stays usable, and the
// same file can then have a second one, on both engines.
func TestUploadGrantsBeforeSessions(t *testing.T) {
	eachEngine(t, "cadenza_upload_slots_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 57); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO upload_grants (owner_id, sha256, size, upload_id, created_at) VALUES ('o', 'aa', 5, 'u_old', 7)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO upload_grants (owner_id, sha256, size, upload_id, session_id, created_at) VALUES ('o', 'aa', 5, 'u_new', 's', 8)`)
		var id, session string
		var size, at, count int64
		if err := d.QueryRowContext(ctx, `SELECT upload_id, session_id, size, created_at, (SELECT COUNT(*) FROM upload_grants)
			FROM upload_grants ORDER BY created_at LIMIT 1`).Scan(&id, &session, &size, &at, &count); err != nil {
			t.Fatal(err)
		}
		if id != "u_old" || session != "" || size != 5 || at != 7 || count != 2 {
			t.Fatalf("the old grant is %q for %q, size %d, at %d, of %d", id, session, size, at, count)
		}
	})
}
