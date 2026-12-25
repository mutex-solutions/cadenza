package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Public pages from before are on, never end and keep their address, and
// invites from before keep their rule, on both engines.
func TestPagesFromBeforeAreOnAndNeverEnd(t *testing.T) {
	eachEngine(t, "cadenza_public_pages_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 69); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
			VALUES ('c_1', 'ana', 'x', 'public', '{}', '{}', '', 'k_1', 1, 1)`)
		exec(t, d, engine, `INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link,
			to_person, recipient_id, version, sync, sent_by, created_at, updated_at)
			VALUES ('sc_1', 'ana', 't_1', 'Plan', 'public', 'h_1', 'c_1', '', 'https://team.test/p/x', '', '', 1, 'auto', '', 1, 1)`)
		exec(t, d, engine, `INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at)
			VALUES ('in_1', 'ana', 'thu@example.com', 'c_1', 'h', 1, 2)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var set int64
		if err := d.QueryRowContext(ctx, `SELECT c.ends_at + c.off_at + s.ends_at + s.off_at + s.sync_paused + i.email_only
			FROM copies c, sent_copies s, share_invites i`).Scan(&set); err != nil || set != 0 {
			t.Errorf("set by the upgrade: %d, %v", set, err)
		}
		var slug, link, sync, name string
		if err := d.QueryRowContext(ctx, `SELECT c.slug, s.link, s.sync, s.name FROM copies c, sent_copies s`).Scan(&slug, &link, &sync, &name); err != nil {
			t.Fatal(err)
		}
		if slug != "x" || link != "https://team.test/p/x" || sync != "auto" || name != "" {
			t.Errorf("changed by the upgrade: %q %q %q %q", slug, link, sync, name)
		}
	})
}
