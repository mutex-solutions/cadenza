package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Copies sent before the sender's view was kept go on showing what it shows
// now, on both engines.
func TestCopiesBeforeDeliveredKeepTheSendersView(t *testing.T) {
	eachEngine(t, "cadenza_copy_delivered_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 36); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO share_contacts (owner_id, person_id, created_at) VALUES ('friend', 'ana', 1)`)
		type row struct {
			id, person, state, prev string
			delivered               int64
			opened                  int64
		}
		rows := []row{
			{"c_delivered", "bao", "accepted", "", 1, 0},
			{"c_once", "bao", "accepted", "request", 0, 0},
			{"c_blocked", "bao", "blocked", "accepted", 0, 0},
			{"c_contact", "friend", "accepted", "request", 1, 5},
		}
		for _, r := range rows {
			exec(t, d, engine, `INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
				VALUES ('`+r.id+`', 'ana', '`+r.id+`', 'person', '{}', '{}', '', '', 1, 1)`)
			exec(t, d, engine, `INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at)
				VALUES ('`+r.id+`', '`+r.person+`', '`+r.state+`', '`+r.prev+`', 5, 1, 1)`)
		}
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			var delivered, opened int64
			if err := d.QueryRowContext(ctx, `SELECT delivered, opened_at FROM copy_recipients WHERE copy_id = '`+r.id+`'`).Scan(&delivered, &opened); err != nil {
				t.Fatal(err)
			}
			if delivered != r.delivered || opened != r.opened {
				t.Errorf("%s: delivered %d, opened at %d", r.id, delivered, opened)
			}
		}
	})
}
