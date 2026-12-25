package sqlstore

import (
	"context"
	"database/sql"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// A server from before everybody got a handle: the handles people have stay
// live, look-alikes included, and nobody who has an account is asked.
func TestHandlesFromBeforeStayLive(t *testing.T) {
	eachEngine(t, "cadenza_handles_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 60); err != nil { // v0.3.6
			t.Fatal(err)
		}
		handles := map[string]string{"o_1": "mai1", "o_2": "mail", "o_3": "rn.vv-0_1i53", "o_4": "", "o_5": "vvv", "o_6": "rrn", "o_7": "3.0-tran.i", "o_8": "r.n"}
		for id, h := range handles {
			exec(t, d, engine, `INSERT INTO accounts (id, email, name, role, created_at) VALUES ('`+id+`', '`+id+`@example.com', '', 'member', 1)`)
			exec(t, d, engine, `INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send) VALUES ('`+id+`', '`+h+`', 'N', '', 'contacts')`)
		}
		exec(t, d, engine, `INSERT INTO accounts (id, email, name, role, created_at) VALUES ('o_9', 'o_9@example.com', '', 'member', 1)`)
		handles["o_9"] = ""
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		for id, h := range handles {
			var handle, key, kept, who string
			var asked bool
			var changed int64
			if err := d.QueryRowContext(ctx, `SELECT handle, handle_key, kept, asked, changed_at, who_can_send FROM share_profiles WHERE owner_id = '`+id+`'`).
				Scan(&handle, &key, &kept, &asked, &changed, &who); err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			want := map[bool]string{true: "approve", false: "contacts"}[id == "o_9"]
			if handle != h || key != sharingdomain.Skeleton(h) || kept != "" || !asked || changed != 0 || who != want {
				t.Errorf("%s: handle %q key %q (want %q) kept %q asked %v changed %d, %s may send", id, handle, key, sharingdomain.Skeleton(h), kept, asked, changed, who)
			}
		}
	})
}
