package sqlstore

import (
	"database/sql"
	"strings"
	"testing"
)

// The upgrade marks what was hidden from every agent before it, and nothing
// else: not what follows the level, nor what all agents may read.
func TestPrivateArtifactsMigration(t *testing.T) {
	eachEngine(t, "cadenza_private_artifacts_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 78); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"hidden", "machine", "agents", "asks", "plain"} {
			exec(t, d, engine, `INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, author, kind)
				VALUES ('`+id+`', 'o_1', '', '', '', 'open', 2, 1, 1, 'owner', 'canvas')`)
		}
		exec(t, d, engine, `INSERT INTO artifact_access (owner_id, artifact_id, rule, machine_id, hidden, updated_at) VALUES
			('o_1', 'hidden', 'owner', '', 1, 1), ('o_1', 'machine', 'machine', 'm_1', 1, 1), ('o_1', 'agents', 'agents', '', 1, 1),
			('o_1', 'asks', 'owner', '', 0, 1), ('o_2', 'plain', 'owner', '', 1, 1)`)
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		rows, err := d.QueryContext(t.Context(), `SELECT id FROM threads WHERE agents_hidden ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			got = append(got, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if s := strings.Join(got, " "); s != "hidden machine" {
			t.Fatalf("after the upgrade %q are hidden, want the hidden one and the one for a computer", s)
		}
	})
}
