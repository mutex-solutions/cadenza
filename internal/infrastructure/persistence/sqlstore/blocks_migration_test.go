package sqlstore

import (
	"database/sql"
	"maps"
	"testing"
)

// pairs reads a query's two columns as a map.
func pairs(t *testing.T, d *sql.DB, query string) map[string]string {
	t.Helper()
	rows, err := d.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			t.Fatal(err)
		}
		out[k] = v
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// A block of before keeps what the person blocked saw at the upgrade: the
// handle from the block where a later change is known, else the one of now.
func TestEarlierBlocksKeepWhatIsKnown(t *testing.T) {
	eachEngine(t, "cadenza_blocks_names_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 82); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine,
			`INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send, changed_at) VALUES
			('stayed', 'stayed', 'Stayed', '', '', 0), ('before', 'before.now', 'Before', '', '', 50), ('moved', 'moved.now', 'Moved', '', '', 300),
			('forgotten', 'forgotten.now', 'Forgotten', '', '', 300), ('taken', '', 'Taken', '', '', 0), ('unnamed', '', '', '', '', 0)`,
			`INSERT INTO share_old_handles (id, key_hash, owner_id, handle, why, ended_at, held_until) VALUES
			('1', 'a', 'before', 'before.old', 'changed', 50, 60), ('2', 'b', 'moved', 'moved.first', 'changed', 200, 210),
			('3', 'c', 'moved', 'moved.second', 'changed', 300, 310), ('4', 'd', 'taken', 'taken.old', 'taken', 100, 0)`,
			`INSERT INTO share_blocks (owner_id, person_id, created_at) VALUES ('stayed', 'ana', 100), ('before', 'ana', 100), ('moved', 'ana', 100),
			('moved', 'bob', 250), ('forgotten', 'ana', 100), ('taken', 'ana', 100), ('unnamed', 'ana', 100), ('nobody', 'ana', 100)`)
		if err := MigrateTo(t.Context(), d, engine, 83); err != nil {
			t.Fatal(err)
		}
		got := pairs(t, d, `SELECT owner_id || '>' || person_id, handle || '/' || name FROM share_blocks`)
		want := map[string]string{"stayed>ana": "stayed/Stayed", "before>ana": "before.now/Before", "moved>ana": "moved.first/Moved",
			"moved>bob": "moved.second/Moved", "forgotten>ana": "/Forgotten", "taken>ana": "taken.old/Taken", "unnamed>ana": "/", "nobody>ana": "/"}
		if !maps.Equal(got, want) {
			t.Errorf("the blocks say %v, want %v", got, want)
		}
	})
}
