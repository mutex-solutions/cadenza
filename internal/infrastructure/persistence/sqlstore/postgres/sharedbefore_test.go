package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestWhatWasSharedBeforeStaysAsItWas(t *testing.T) {
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	dsn := storetest.PostgresDB(t, admin, "").String()
	db, err := openDB(dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storetest.SharedBefore(t, db, "postgres", func(t *testing.T) storetest.Store {
		s, err := Open(context.Background(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}
