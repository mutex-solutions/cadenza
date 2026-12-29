package sqlstore

import (
	"database/sql"
	"fmt"
	"testing"
)

// Notifications from before say nothing of when they were due, also when the
// upgrade stopped halfway and starts again, and a server of the version before
// goes on writing its own beside the new one.
func TestNotificationsFromBeforeDontSayWhenTheyWereDue(t *testing.T) {
	eachEngine(t, "cadenza_notification_due_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		if err := MigrateTo(ctx, d, engine, 90); err != nil {
			t.Fatal(err)
		}
		add := func(id string) {
			exec(t, d, engine, fmt.Sprintf(`INSERT INTO notifications (id, owner_id, device_id, provider, title, body, thread_id, status, error, created_at, kind)
				VALUES ('%s', 'o_1', 'd_1', 'relay', 'New', '', 't_1', 'sent', '', 7, 'review')`, id))
		}
		add("n_before")
		body, err := schemaFS.ReadFile("schema/" + engine + "/0091_notification_due.sql")
		if err != nil {
			t.Fatal(err)
		}
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil { // the server was stopped here
			t.Fatal(err)
		}
		add("n_between")
		for range 2 {
			if err := Migrate(ctx, d, engine); err != nil {
				t.Fatal(err)
			}
		}
		add("n_beside")
		var n int
		if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE due_at = 0 AND created_at = 7`).Scan(&n); err != nil || n != 3 {
			t.Fatalf("%d of 3 notifications are as they were, %v", n, err)
		}
	})
}
