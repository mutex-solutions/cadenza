package postgres

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Stopping the invitations to an address doesn't read everybody's.
func TestStoppingInvitesReadsOnlyThoseToTheAddress(t *testing.T) {
	s := openTest(t)
	for _, q := range []string{
		`INSERT INTO invites (id, token_hash, email, role, invited_by, created_at, expires_at, accepted_by)
		 SELECT n::text, n::text, n || '@example.com', 'member', 'o_1', n, n, '' FROM generate_series(1, 5000) n`,
		`INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at)
		 SELECT n::text, 'o_1', n || '@example.com', 'c_1', n::text, n, n FROM generate_series(1, 5000) n`,
		`ANALYZE invites, share_invites`,
	} {
		if _, err := s.p.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	for q, want := range storetest.InviteIndexes {
		var raw string
		if err := s.p.QueryRowContext(t.Context(), "EXPLAIN (FORMAT JSON) "+storetest.NamedQuery(t, q[0], q[1], "'5'")).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(raw, `"Index Name": "`+want+`"`) {
			t.Errorf("%s doesn't use %s: %s", q[1], want, raw)
		}
	}
}
