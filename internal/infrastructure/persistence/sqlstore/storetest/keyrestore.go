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
	exec(`INSERT INTO key_helpers (owner_id, machine_id, helper_id, verify_key, statement, signature, state, round, warned, created_at, changed_at)
		VALUES ('o_1', 'm_1', 'h_1', 'k', 's', 'g', 'approved', 3, 'unknown', 1, 1)`)
	put := `INSERT INTO key_requests (id, owner_id, machine_id, session_id, helper_id, verify_key, request, signature, asked_at, deadline_at, state, result, uses, status, sealed, closed_at) VALUES `
	exec(put + `('kr_sent', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'sent', '', 0, 0, 'sealed bytes', NULL)`)
	exec(put + `('kr_live', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'live', '', 2, 200, NULL, NULL)`)
	exec(put + `('kr_stopping', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'stopping', '', 1, 200, NULL, NULL)`)
	exec(put + `('kr_waiting', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'waiting', '', 0, 0, NULL, NULL)`)
	exec(put + `('kr_done', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'closed', 'exit', 3, 200, NULL, 5)`)
}

// KeyRowsAfterRestore checks a database that was restored from a backup of
// SeedKeyRows: the computer and the request that was over are as they were,
// and what was open is closed as restored, without its sealed bytes. A
// request that was in use says that its last count is missing.
func KeyRowsAfterRestore(t *testing.T, db *sql.DB) {
	t.Helper()
	c := t.Context()
	var state, warned string
	var round int
	if err := db.QueryRowContext(c, `SELECT state, round, warned FROM key_helpers WHERE owner_id = 'o_1' AND machine_id = 'm_1'`).
		Scan(&state, &round, &warned); err != nil || state != "approved" || round != 3 || warned != "unknown" {
		t.Errorf("the computer after a restore: %s, round %d, warned %s, %v; want it as it was", state, round, warned, err)
	}
	for id, want := range map[string]closedRequest{
		"kr_sent":     {"restored", 0, false},
		"kr_live":     {"restored", 2, true},
		"kr_stopping": {"restored", 1, true},
		"kr_waiting":  {"restored", 0, false},
		"kr_done":     {"exit", 3, false},
	} {
		requestIsClosed(t, db, id, want)
	}
}

// closedRequest is how a request for a key ended.
type closedRequest struct {
	result  string
	uses    int
	missing bool // the helper's last count
}

func requestIsClosed(t *testing.T, db *sql.DB, id string, want closedRequest) {
	t.Helper()
	var state string
	var got closedRequest
	var sealed sql.NullString
	var closed sql.NullInt64
	if err := db.QueryRowContext(t.Context(), `SELECT state, result, uses, last_report_missing, sealed, closed_at FROM key_requests WHERE id = $1`, id).
		Scan(&state, &got.result, &got.uses, &got.missing, &sealed, &closed); err != nil {
		t.Errorf("%s after a restore: %v", id, err)
		return
	}
	if state != "closed" || got != want || sealed.Valid {
		t.Errorf("%s after a restore: %s, %+v, sealed bytes kept %v; want closed, %+v, none", id, state, got, sealed.Valid, want)
	}
	// Kept for its month from the restore on; one that was over keeps its time.
	now := time.Since(time.UnixMilli(closed.Int64)).Abs() < time.Hour
	if now != (want.result == "restored") {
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
