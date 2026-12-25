package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// After the update the owner is told once about each source where agents
// could already publish, and about no other. Links from before keep the
// setting they had, whoever chose it, and received copies forget which agent
// sent them.
func TestAgentLinksFromBefore(t *testing.T) {
	eachEngine(t, "cadenza_agent_links_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 39); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO share_hosts (id, owner_id, name, url, host_key, agents_may_publish, publishes, created_at)
			VALUES ('h_on', 'o', 'on', 'https://a.test', 'hk', 1, 1, 1), ('h_asks', 'o', 'asks', 'https://b.test', 'hk', 0, 1, 1),
			('h_off', 'o', 'off', 'https://c.test', 'hk', 1, 0, 1)`)
		exec(t, d, engine, `INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link, to_person,
			recipient_id, version, sync, sent_by, created_at, updated_at) VALUES ('sc_1', 'o', 't_1', 'T', 'public', 'h_on', 'c_1', '', 'l', '',
			'', 1, 'manual', 'Codex', 1, 1)`)
		exec(t, d, engine, `INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
			VALUES ('c_1', 'o', 's', 'public', '{}', '{}', 'Codex', '', 1, 1)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		notices := map[string]int{}
		rows, err := d.QueryContext(ctx, `SELECT id, publish_notice FROM share_hosts`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				t.Fatal(err)
			}
			notices[id] = n
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if notices["h_on"] != 1 || notices["h_asks"] != 0 || notices["h_off"] != 0 {
			t.Fatalf("notices %v", notices)
		}
		var syncSet int
		var machine, sentBy, received string
		if err := d.QueryRowContext(ctx, `SELECT s.sync_set, s.machine_id, s.sent_by, c.sent_by FROM sent_copies s
			JOIN copies c ON c.id = s.remote_id`).Scan(&syncSet, &machine, &sentBy, &received); err != nil {
			t.Fatal(err)
		}
		if syncSet != 1 || machine != "" || sentBy != "Codex" || received != "" {
			t.Fatalf("an old link: sync_set %d, machine %q, by %q, copy by %q", syncSet, machine, sentBy, received)
		}
	})
}
