package sqlstore

import (
	"database/sql"
	"testing"
)

// A computer paired before its approver was kept stays paired, and names no
// device: nobody approved by code may take it for theirs.
func TestOldComputersNameNoApprover(t *testing.T) {
	eachEngine(t, "cadenza_machine_approver_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 96); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO machines (id, owner_id, name, key_hash, created_at, last_seen_at) VALUES ('m_old', 'ana', 'desk', 'hash', 1, 2)`)
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		var name, key, by string
		var removed sql.NullInt64
		if err := d.QueryRowContext(t.Context(), `SELECT name, key_hash, approved_by, removed_at FROM machines WHERE id = 'm_old'`).Scan(&name, &key, &by, &removed); err != nil {
			t.Fatal(err)
		}
		if name != "desk" || key != "hash" || by != "" || removed.Valid {
			t.Errorf("after the upgrade: name %q, key %q, approver %q, removed %v", name, key, by, removed)
		}
	})
}
