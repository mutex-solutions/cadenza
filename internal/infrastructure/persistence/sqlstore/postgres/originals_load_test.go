package postgres

import (
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func BenchmarkSharedSave(b *testing.B) {
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		b.Skip("CADENZA_TEST_POSTGRES not set")
	}
	s, err := Open(b.Context(), storetest.PostgresDB(b, admin, "").String())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	storetest.BenchmarkSharedSave(b, s)
}
