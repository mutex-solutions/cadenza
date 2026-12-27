package postgres

import (
	"database/sql"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestKeyPurge(t *testing.T) {
	storetest.KeyPurge(t, func(t *testing.T) (storetest.KeyStore, *sql.DB) {
		s := openTest(t)
		return s, s.p.Write
	})
}

func TestKeyBackup(t *testing.T) {
	s := openTest(t)
	url, in := os.Getenv("CADENZA_TEST_POSTGRES"), RestoreInput{Dir: t.TempDir(), Force: true}
	storetest.KeyBackup(t, s, func() {
		var err error
		if in.SchemaVersion, in.Tables, _, err = Snapshot(t.Context(), url, in.Dir); err != nil {
			t.Fatal(err)
		}
	}, func() storetest.KeyStore {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := Restore(t.Context(), url, in); err != nil {
			t.Fatal(err)
		}
		restored, err := Open(t.Context(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { restored.Close() })
		return restored
	})
}
