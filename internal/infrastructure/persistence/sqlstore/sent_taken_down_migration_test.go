package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Copies sent before a source could say a page was taken down are not
// marked so, on both engines.
func TestCopiesSentBeforeAreNotTakenDown(t *testing.T) {
	eachEngine(t, "cadenza_sent_taken_down_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 38); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link,
			to_person, recipient_id, version, sync, sent_by, created_at, updated_at)
			VALUES ('sc_1', 'ana', 't_1', 'Plan', 'public', 'h_1', 'c_1', '', 'https://team.test/p/x', '', '', 1, 'manual', '', 1, 1)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var down int64
		if err := d.QueryRowContext(ctx, `SELECT taken_down FROM sent_copies WHERE id = 'sc_1'`).Scan(&down); err != nil || down != 0 {
			t.Fatalf("taken_down = %d, %v", down, err)
		}
	})
}
