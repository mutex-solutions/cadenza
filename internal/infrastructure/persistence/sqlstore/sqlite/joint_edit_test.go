package sqlite_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/editingtest"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

func TestJointEditing(t *testing.T) {
	editingtest.Run(t, func(t *testing.T) storetest.Store {
		s, err := sqlite.OpenWrapped(t.Context(), ":memory:", migrated.Driver, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}
