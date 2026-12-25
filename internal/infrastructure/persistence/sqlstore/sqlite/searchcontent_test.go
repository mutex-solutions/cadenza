package sqlite

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

// The index of search inside the content loses what is deleted and equals
// what building it again gives. After each case the word index, one row per
// artifact, holds exactly the words of the places left.
func TestSearchIndex(t *testing.T) {
	storetest.SearchIndex(t, func(t *testing.T) (storetest.Store, sqlstore.Execer, sqlstore.Dialect) {
		s := openMemory(t)
		t.Cleanup(func() {
			if err := checkSearchIndex(context.Background(), s.p.Write); err != nil {
				t.Error(err)
			}
		})
		return s, s.p, dialect
	})
}

// Search finds the text of an imported account's artifacts.
func TestContentAfterImport(t *testing.T) {
	storetest.ContentAfterImport(t, openMemory(t), openMemory(t))
}

// Text from before search inside the content is found after the upgrade,
// also when a backup taken before it is restored.
func TestUpgradeContent(t *testing.T) {
	upgraded(t, storetest.SeedOldContent, func(t *testing.T, s *Store) { storetest.CheckOldContent(t, s) })
}

// Older artifacts are read while the server runs. After each case the word
// index holds exactly the words of the places.
func TestSearchFill(t *testing.T) {
	storetest.SearchFill(t, func(t *testing.T) (storetest.Store, *sqlstore.Pools, sqlstore.Dialect) {
		s := openMemory(t)
		t.Cleanup(func() {
			if err := checkSearchIndex(context.Background(), s.p.Write); err != nil {
				t.Error(err)
			}
		})
		return s, s.p, dialect
	})
}

// Answers stored together write their artifact's row of the word index once,
// and all of them are found.
func TestABatchIndexesItsArtifactOnce(t *testing.T) {
	count := sqlcount.New(time.Hour)
	s, err := OpenWrapped(t.Context(), ":memory:", func(d driver.Driver) driver.Driver { return count.Wrap(migrated.Driver(d)) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	storetest.AnswersTogether(t, s, func(store func()) {
		count.StartTrace()
		store()
		wrote := 0
		for _, q := range count.EndTrace() {
			if strings.HasPrefix(q.SQL, "INSERT INTO threads_search") {
				wrote += q.Count
			}
		}
		if wrote != 2 {
			t.Errorf("the rows of two artifacts were written %d times", wrote)
		}
	})
	if err := checkSearchIndex(t.Context(), s.p.Write); err != nil {
		t.Error(err)
	}
}
