package sqlstore

import (
	"database/sql"
	"fmt"
	"testing"
)

// Links and invitations from before their sender's name was kept get the name
// the sender has at the upgrade, whichever version the server had before. A
// name that is there stays, and without one on the profile it stays empty.
func TestOldLinksAndInvitationsGetTheirSendersName(t *testing.T) {
	const kept = 93 // the step that keeps names
	for release, from := range map[string]int64{"v0.3.25": 91, "v0.3.26": 95} {
		t.Run(release, func(t *testing.T) {
			eachEngine(t, "cadenza_sender_names_test", func(t *testing.T, d *sql.DB, engine string) {
				if err := MigrateTo(t.Context(), d, engine, from); err != nil {
					t.Fatal(err)
				}
				for owner, name := range map[string]string{"ana": "Ana Lê", "bao": ""} {
					exec(t, d, engine, fmt.Sprintf(`INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send) VALUES ('%s', '%s', '%s', '', 'approve')`, owner, owner, name))
				}
				add := func(id, sender string) {
					exec(t, d, engine,
						fmt.Sprintf(`INSERT INTO share_links (id, owner_id, artifact_id, role, token_hash, address_sealed, created_at) VALUES ('%s', '%s', 't_1', 'view', '%s', '', 1)`, id, sender, id),
						fmt.Sprintf(`INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at) VALUES ('%s', '%s', 'mai@example.com', 'c_1', '%s', 1, 9)`, id, sender, id))
				}
				want := map[string]string{"old": "Ana Lê", "nameless": "", "gone": ""}
				add("old", "ana")
				add("nameless", "bao")
				add("gone", "nobody")
				if from >= kept {
					add("named", "ana")
					exec(t, d, engine, `UPDATE share_links SET sender_name = 'Then' WHERE id = 'named'`, `UPDATE share_invites SET sender_name = 'Then' WHERE id = 'named'`)
					want["named"] = "Then"
				}
				check := func(when string) {
					t.Helper()
					for _, table := range []string{"share_links", "share_invites"} {
						for id, name := range want {
							var got string
							if err := d.QueryRowContext(t.Context(), rebind(engine, `SELECT sender_name FROM `+table+` WHERE id = ?`), id).Scan(&got); err != nil || got != name {
								t.Errorf("%s: %s %s has the name %q, want %q (%v)", when, table, id, got, name, err)
							}
						}
					}
				}
				if err := Migrate(t.Context(), d, engine); err != nil {
					t.Fatal(err)
				}
				check("upgraded")
				// A later start leaves the names alone, also when a profile changed.
				exec(t, d, engine, `UPDATE share_profiles SET name = 'Later'`)
				if err := Migrate(t.Context(), d, engine); err != nil {
					t.Fatal(err)
				}
				check("started again")
			})
		})
	}
}
