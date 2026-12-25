package sqlite

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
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
	s := openMemory(t)
	// Each row the word index gets has one in its table of sizes.
	for _, q := range []string{
		`CREATE TABLE row_written (id INTEGER)`,
		`CREATE TRIGGER row_written AFTER INSERT ON threads_search_docsize BEGIN INSERT INTO row_written VALUES (NEW.id); END`,
	} {
		if _, err := s.p.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	written := func() (n int) {
		t.Helper()
		if err := s.p.Write.QueryRowContext(t.Context(), `SELECT count(*) FROM row_written`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	storetest.AnswersTogether(t, s, func(store func()) {
		before := written()
		if before == 0 {
			t.Fatal("the rows written before the answers were not counted")
		}
		store()
		if n := written() - before; n != 2 {
			t.Errorf("the rows of two artifacts were written %d times", n)
		}
	})
	if err := checkSearchIndex(t.Context(), s.p.Write); err != nil {
		t.Error(err)
	}
}
