package sqlstore

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

// The upgrade changes no invitation, whatever address it holds, and new ones
// to such an address can still be stored.
func TestInvitationsSurviveTheIndexByAddress(t *testing.T) {
	// Longer than PostgreSQL takes into a B-tree, and nothing to compress.
	var long strings.Builder
	for i := range 200 {
		fmt.Fprintf(&long, "%x", sha256.Sum256([]byte{byte(i)}))
	}
	emails := []string{"mai@example.com", "mai@example.com", "", long.String() + "@example.com"}
	eachEngine(t, "cadenza_invites_by_email_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 88); err != nil {
			t.Fatal(err)
		}
		add := func(prefix string) {
			for i, email := range emails {
				for _, ended := range []string{"NULL", "7"} {
					id := fmt.Sprint(prefix, i, ended)
					exec(t, d, engine,
						fmt.Sprintf(`INSERT INTO invites (id, token_hash, email, role, invited_by, created_at, expires_at, accepted_by, closed_at)
							VALUES ('%s', '%s', '%s', 'member', 'o_1', 1, 9, '', %s)`, id, id, email, ended),
						fmt.Sprintf(`INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at, claimed_at)
							VALUES ('%s', 'o_1', '%s', 'c_1', '%s', 1, 9, %s)`, id, email, id, ended))
				}
			}
		}
		add("old")
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		add("new")
		for _, q := range []string{
			`SELECT COUNT(*) FROM invites WHERE email = $1 AND closed_at IS NULL`, `SELECT COUNT(*) FROM share_invites WHERE email = $1 AND claimed_at IS NULL`,
			`SELECT COUNT(*) FROM invites WHERE email = $1 AND closed_at = 7`, `SELECT COUNT(*) FROM share_invites WHERE email = $1 AND claimed_at = 7`,
		} {
			for email, want := range map[string]int{emails[0]: 4, "": 2, emails[3]: 2} {
				var n int
				if err := d.QueryRowContext(t.Context(), q, email).Scan(&n); err != nil || n != want {
					t.Errorf("%s for an address of %d characters: %d, want %d, %v", q, len(email), n, want, err)
				}
			}
		}
	})
}
