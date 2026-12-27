package postgres

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// A backup copies the rows about keys as they are; the database restored from
// it has closed what was open.
func TestRestoreClosesOpenKeyRequests(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storetest.SeedKeyRows(t, db)
	dir := t.TempDir()
	version, tables, _, err := Snapshot(ctx, url, dir)
	if err != nil {
		t.Fatal(err)
	}
	if version < 77 || !slices.Contains(tables, "key_helpers") || !slices.Contains(tables, "key_requests") {
		t.Fatalf("the backup is at %d with %v", version, tables)
	}
	var sealed string
	if err := db.QueryRow(`SELECT sealed FROM key_requests WHERE id = 'kr_sent'`).Scan(&sealed); err != nil || sealed != "sealed bytes" {
		t.Errorf("taking a backup changed its source: %q, %v", sealed, err)
	}
	if _, err := Restore(ctx, url, RestoreInput{Dir: dir, Tables: tables, SchemaVersion: version, Force: true}); err != nil {
		t.Fatal(err)
	}
	storetest.KeyRowsAfterRestore(t, db)
}

// A backup from before the tables about keys restores to empty ones, and its
// devices can't show a request for a key. Restoring it again does the same.
func TestRestoreOfABackupFromBeforeKeys(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	ctx := context.Background()
	db, err := openDB(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlstore.MigrateTo(ctx, db, "postgres", 76); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO devices (id, owner_id, provider, token, name, created_at, last_ok_at) VALUES ('d_old', 'o_1', 'relay', '"h"', 'Pixel', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	version, tables, _, err := Snapshot(ctx, url, dir)
	if err != nil {
		t.Fatal(err)
	}
	if version != 76 || slices.Contains(tables, "key_helpers") {
		t.Fatalf("the old backup is at %d with %v", version, tables)
	}
	for range 2 {
		if _, err := Restore(ctx, url, RestoreInput{Dir: dir, Tables: tables, SchemaVersion: version, Force: true}); err != nil {
			t.Fatal(err)
		}
		storetest.NoKeysAfterRestore(t, db)
	}
}
