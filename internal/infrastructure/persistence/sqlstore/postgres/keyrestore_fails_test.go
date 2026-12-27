package postgres

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// A restore that can't close what was open fails and leaves no row of it. The
// restore makes the tables anew, so an event trigger puts what refuses the
// closing on the new table.
func TestRestoreFailsWhenKeyRequestsStayOpen(t *testing.T) {
	st := openTest(t)
	db := st.p.Write
	storetest.SeedKeyRows(t, db)
	url, dir := os.Getenv("CADENZA_TEST_POSTGRES"), t.TempDir()
	version, tables, _, err := Snapshot(t.Context(), url, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if db, err = openDB(url, nil); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	undo := `DROP EVENT TRIGGER IF EXISTS stays_open; DROP SCHEMA IF EXISTS stays_open CASCADE`
	defer func() {
		if _, err := db.Exec(undo); err != nil {
			t.Error(err)
		}
	}()
	if _, err := db.Exec(undo + `;
		CREATE SCHEMA stays_open;
		CREATE FUNCTION stays_open.refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'stays open'; END $$;
		CREATE FUNCTION stays_open.put() RETURNS event_trigger LANGUAGE plpgsql AS $$ BEGIN
			IF to_regclass('key_requests') IS NOT NULL AND NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'stay' AND tgrelid = to_regclass('key_requests')) THEN
				CREATE TRIGGER stay BEFORE UPDATE ON key_requests FOR EACH ROW EXECUTE FUNCTION stays_open.refuse();
			END IF;
		END $$;
		CREATE EVENT TRIGGER stays_open ON ddl_command_end WHEN TAG IN ('CREATE TABLE') EXECUTE FUNCTION stays_open.put()`); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(t.Context(), url, RestoreInput{Dir: dir, Tables: tables, SchemaVersion: version, Force: true}); err == nil || !strings.Contains(err.Error(), "stays open") {
		t.Errorf("restored although a request stays open: %v", err)
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM key_requests`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d requests after a restore that failed, %v", rows, err)
	}
}
