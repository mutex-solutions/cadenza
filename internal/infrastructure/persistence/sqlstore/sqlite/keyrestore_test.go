package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

func rawFile(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", fileURI(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// A backup copies the rows about keys as they are; the database restored from
// it has closed what was open.
func TestRestoreClosesOpenKeyRequests(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	src := rawFile(t, path)
	storetest.SeedKeyRows(t, src)
	cp := filepath.Join(t.TempDir(), "copy.sqlite")
	version, _, err := Snapshot(ctx, path, cp)
	if err != nil {
		t.Fatal(err)
	}
	var sealed string
	if err := rawFile(t, cp).QueryRow(`SELECT sealed FROM key_requests WHERE id = 'kr_sent'`).Scan(&sealed); err != nil || sealed != "sealed bytes" {
		t.Errorf("the backup does not have the rows as they were: %q, %v", sealed, err)
	}
	to := filepath.Join(t.TempDir(), "restored.db")
	if _, err := Restore(ctx, cp, to, version, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := src.QueryRow(`SELECT sealed FROM key_requests WHERE id = 'kr_sent'`).Scan(&sealed); err != nil || sealed != "sealed bytes" {
		t.Errorf("a restore changed the source: %q, %v", sealed, err)
	}
	storetest.KeyRowsAfterRestore(t, rawFile(t, to))
}

// A backup from before the tables about keys restores to empty ones, and its
// devices can't show a request for a key.
func TestRestoreOfABackupFromBeforeKeys(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	old := rawFile(t, path)
	if err := sqlstore.MigrateTo(ctx, old, "sqlite", 76); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO devices (id, owner_id, provider, token, name, created_at, last_ok_at) VALUES ('d_old', 'o_1', 'relay', '"h"', 'Pixel', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(t.TempDir(), "copy.sqlite")
	version, _, err := Snapshot(ctx, path, cp)
	if err != nil || version != 76 {
		t.Fatalf("the old backup is at %d, %v", version, err)
	}
	to := filepath.Join(t.TempDir(), "restored.db")
	if _, err := Restore(ctx, cp, to, version, false, nil); err != nil {
		t.Fatal(err)
	}
	storetest.NoKeysAfterRestore(t, rawFile(t, to))
}

// A restore that can't close what was open puts no database in place.
func TestRestoreFailsWhenKeyRequestsStayOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	src := rawFile(t, path)
	storetest.SeedKeyRows(t, src)
	if _, err := src.Exec(`CREATE TRIGGER stay BEFORE UPDATE ON key_requests BEGIN SELECT RAISE(ABORT, 'stays open'); END`); err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(t.TempDir(), "copy.sqlite")
	version, _, err := Snapshot(context.Background(), path, cp)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "restored.db")
	if _, err := Restore(context.Background(), cp, to, version, false, nil); err == nil || !strings.Contains(err.Error(), "stays open") {
		t.Errorf("restored although a request stays open: %v", err)
	}
	for _, p := range []string{to, to + ".restoring"} {
		if fileExists(p) {
			t.Errorf("%s is there", p)
		}
	}
}
