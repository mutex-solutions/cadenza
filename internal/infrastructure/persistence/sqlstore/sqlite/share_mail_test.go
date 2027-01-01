package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/testkit/sharemail"
)

func memory(t *testing.T) storetest.Store {
	t.Helper()
	s, err := sqlite.OpenWrapped(t.Context(), ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAnEmailGoesOutOnlyWhileItHolds(t *testing.T) { sharemail.Reasons(t, memory) }

func TestAnEmailIsAskedAboutBeforeEachTry(t *testing.T) { sharemail.Moments(t, memory) }

func TestEmailsInRandomOrders(t *testing.T) { sharemail.Orders(t, 2000, true, memory) }

func TestACodeGoesOutOnlyWhileItHolds(t *testing.T) { sharemail.Codes(t, memory) }

func TestReadsAtOneMoment(t *testing.T) {
	s, err := sqlite.OpenWrapped(t.Context(), filepath.Join(t.TempDir(), "cadenza.db"), migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	storetest.ReadsAtOneMoment(t, s)
}
