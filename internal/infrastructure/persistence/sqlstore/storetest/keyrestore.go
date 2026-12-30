package storetest

import (
	"database/sql"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// SeedKeyRows puts one computer and five requests for a key into a migrated
// database: one answered, one in use, one that is being stopped, one that
// waits and one over long ago.
func SeedKeyRows(t *testing.T, db *sql.DB) {
	t.Helper()
	exec := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO key_helpers (owner_id, machine_id, helper_id, verify_key, statement, signature, state, round, created_at, changed_at)
		VALUES ('o_1', 'm_1', 'h_1', 'k', 's', 'g', 'approved', 3, 1, 1)`)
	exec(`INSERT INTO key_removed_helpers (owner_id, verify_key, removed_at) VALUES ('o_1', 'k_removed', 7)`)
	put := `INSERT INTO key_requests (id, owner_id, machine_id, session_id, helper_id, verify_key, request, signature, asked_at, deadline_at, state, result, sealed, closed_at) VALUES `
	exec(put + `('kr_sent', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'sent', '', 'sealed bytes', NULL)`)
	exec(put + `('kr_live', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'live', '', NULL, NULL)`)
	exec(`UPDATE key_requests SET method='fill', site='https://studio.test', fields='[{"name":"","kind":"username","label":"Email"}]', submit='send' WHERE id='kr_live'`)
	exec(`INSERT INTO key_runs(owner_id,request_id,attempt,kind,authorized_at,launched,result,code,reason,page)
  VALUES ('o_1','kr_live',1,'auto',1,TRUE,'failed',1,'wrong_site','https://studlo.test')`)
	exec(put + `('kr_stopping', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'stopping', '', NULL, NULL)`)
	exec(put + `('kr_waiting', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'waiting', '', NULL, NULL)`)
	exec(put + `('kr_done', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'closed', 'exit', NULL, 5)`)
}

// KeyRowsAfterRestore checks a database that was restored from a backup of
// SeedKeyRows: the computer and the request that was over are as they were,
// and what was open is closed as restored, without its sealed bytes. An
// identity that was removed stays removed.
func KeyRowsAfterRestore(t *testing.T, db *sql.DB) {
	t.Helper()
	c := t.Context()
	var state string
	var round int
	var n int
	if err := db.QueryRowContext(c, `SELECT count(*) FROM key_requests q JOIN key_runs r ON r.request_id=q.id AND r.owner_id=q.owner_id
 WHERE q.id='kr_live' AND q.method='fill' AND q.site='https://studio.test' AND q.submit='send'
 AND q.fields='[{"name":"","kind":"username","label":"Email"}]' AND r.result='failed' AND r.code=1 AND r.reason='wrong_site' AND r.page='https://studlo.test'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("restored plan or report missing: %v", err)
	}
	var launched bool
	if err := db.QueryRowContext(c, `SELECT launched FROM key_runs WHERE owner_id='o_1' AND request_id='kr_live' AND attempt=1`).Scan(&launched); err != nil || !launched {
		t.Errorf("restored launch missing: %v", err)
	}
	if err := db.QueryRowContext(c, `SELECT state, round FROM key_helpers WHERE owner_id = 'o_1' AND machine_id = 'm_1'`).
		Scan(&state, &round); err != nil || state != "approved" || round != 3 {
		t.Errorf("the computer after a restore: %s, round %d, %v; want it as it was", state, round, err)
	}
	if err := db.QueryRowContext(c, `SELECT COUNT(*) FROM key_removed_helpers WHERE owner_id = 'o_1' AND verify_key = 'k_removed' AND removed_at = 7`).Scan(&n); err != nil || n != 1 {
		t.Errorf("a removed identity is forgotten after a restore: %d, %v", n, err)
	}
	for id, want := range map[string]string{"kr_sent": "restored", "kr_live": "restored", "kr_stopping": "restored", "kr_waiting": "restored", "kr_done": "exit"} {
		requestIsClosed(t, db, id, want)
	}
}

func requestIsClosed(t *testing.T, db *sql.DB, id, want string) {
	t.Helper()
	var state, result string
	var sealed sql.NullString
	var closed sql.NullInt64
	if err := db.QueryRowContext(t.Context(), `SELECT state, result, sealed, closed_at FROM key_requests WHERE id = $1`, id).
		Scan(&state, &result, &sealed, &closed); err != nil {
		t.Errorf("%s after a restore: %v", id, err)
		return
	}
	if state != "closed" || result != want || sealed.Valid {
		t.Errorf("%s after a restore: %s %q, sealed bytes kept %v; want closed %q, none", id, state, result, sealed.Valid, want)
	}
	// Kept for its month from the restore on; one that was over keeps its time.
	now := time.Since(time.UnixMilli(closed.Int64)).Abs() < time.Hour
	if now != (want == "restored") {
		t.Errorf("%s closed at %v", id, closed)
	}
}

// NoKeysAfterRestore checks a database restored from a backup from before
// there was anything about keys, with the device d_old: it is up to date, has
// no row about them, and the device can't show a request for one.
func NoKeysAfterRestore(t *testing.T, db *sql.DB) {
	t.Helper()
	var helpers, requests int
	var keys bool
	if err := db.QueryRowContext(t.Context(), `SELECT (SELECT COUNT(*) FROM key_helpers), (SELECT COUNT(*) FROM key_requests), (SELECT keys FROM devices WHERE id = 'd_old')`).
		Scan(&helpers, &requests, &keys); err != nil || helpers != 0 || requests != 0 || keys {
		t.Fatalf("after the restore: %d helpers, %d requests, the old device shows keys %v, %v", helpers, requests, keys, err)
	}
	if v, err := sqlstore.SchemaVersion(t.Context(), db); err != nil || v < 77 {
		t.Fatalf("schema version %d, %v", v, err)
	}
}
