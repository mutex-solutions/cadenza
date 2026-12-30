package storetest

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// KeyRows checks that what a server keeps about keys for agents stays on it:
// an export leaves it out, an import brings none in, and deleting an account
// takes that account's rows and nobody else's.
func KeyRows(t *testing.T, s Store, db *sql.DB) {
	c := t.Context()
	owners := []kernel.OwnerID{"o_lan", "o_minh"}
	for _, o := range owners {
		must(t, s.Account().CreateAccount(c, &account.Account{ID: o, Email: string(o) + "@example.com", Role: account.RoleMember, CreatedAt: t0}))
		_, err := db.ExecContext(c, `INSERT INTO key_helpers (owner_id, machine_id, helper_id, verify_key, statement, signature, state, created_at, changed_at)
			VALUES ($1, 'm_1', 'marker', 'marker', 'marker', 'marker', 'approved', 1, 1)`, string(o))
		must(t, err)
		_, err = db.ExecContext(c, `INSERT INTO key_requests (id, owner_id, machine_id, session_id, helper_id, verify_key, request, signature, asked_at, deadline_at, state, sealed)
			VALUES ($1, $2, 'm_1', 's_1', 'marker', 'marker', 'marker', 'marker', 1, 2, 'sent', 'marker')`, "kr_"+string(o), string(o))
		must(t, err)
		_, err = db.ExecContext(c, `INSERT INTO key_runs(owner_id,request_id,attempt,kind,authorized_at) VALUES ($1,$2,1,'auto',1)`, string(o), "kr_"+string(o))
		must(t, err)
		_, err = db.ExecContext(c, `INSERT INTO key_removed_helpers (owner_id, verify_key, removed_at) VALUES ($1, 'marker', 1)`, string(o))
		must(t, err)
	}
	rows := export(t, s, "o_lan")
	if text, err := json.Marshal(rows); err != nil || strings.Contains(string(text), "marker") {
		t.Fatalf("an export has rows about keys: %s, %v", text, err)
	}
	// An export someone wrote by hand is refused.
	made := map[string][]account.Row{
		"key_helpers": {{"machine_id": "m_2", "helper_id": "h", "verify_key": "k", "statement": "s", "signature": "g", "state": "approved", "created_at": 1, "changed_at": 1}},
	}
	if err := s.Archive().ImportRows(c, "o_minh", nil, tablesOf(made)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an import with rows about keys: %v, want it refused", err)
	}
	left := func(table string, o kernel.OwnerID) (n int) {
		t.Helper()
		must(t, db.QueryRowContext(c, `SELECT COUNT(*) FROM `+table+` WHERE owner_id = $1`, string(o)).Scan(&n))
		return n
	}
	if n := left("key_helpers", "o_minh"); n != 1 {
		t.Fatalf("after an import: %d helpers, want the one from before", n)
	}
	del := account.Deletion{Owner: "o_lan", Email: "o_lan@example.com", Role: account.RoleMember, Actor: "o_lan"}
	del.Log.ID, del.Log.At = "al_keys", t0
	_, err := s.Archive().DeleteAccount(c, del)
	must(t, err)
	for _, table := range []string{"key_runs", "key_requests", "key_helpers", "key_removed_helpers"} {
		if gone, kept := left(table, "o_lan"), left(table, "o_minh"); gone != 0 || kept != 1 {
			t.Errorf("%s after deleting one account: %d of its rows, %d of the other's", table, gone, kept)
		}
	}
}
