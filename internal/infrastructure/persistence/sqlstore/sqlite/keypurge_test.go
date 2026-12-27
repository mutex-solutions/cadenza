package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestKeyPurge(t *testing.T) {
	storetest.KeyPurge(t, func(t *testing.T) (storetest.KeyStore, *sql.DB) {
		t.Parallel() // each has a database of its own
		s := openMemory(t)
		return s, s.p.Write
	})
}

func TestKeyBackup(t *testing.T) {
	s, path := openFile(t)
	cp, version := filepath.Join(t.TempDir(), "copy.sqlite"), int64(0)
	storetest.KeyBackup(t, s, func() {
		var err error
		if version, _, err = Snapshot(t.Context(), path, cp); err != nil {
			t.Fatal(err)
		}
	}, func() storetest.KeyStore {
		to := filepath.Join(t.TempDir(), "restored.db")
		if _, err := Restore(t.Context(), cp, to, version, false, nil); err != nil {
			t.Fatal(err)
		}
		return open(t, to)
	})
}
