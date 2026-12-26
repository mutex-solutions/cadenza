package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func BenchmarkSharedSave(b *testing.B) {
	s, err := Open(b.Context(), filepath.Join(b.TempDir(), "cadenza.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	storetest.BenchmarkSharedSave(b, s)
}
