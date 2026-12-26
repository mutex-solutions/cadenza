package sqlite

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
	"testing/synctest"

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
		t.Cleanup(func() { checkWritten(t, s) })
		return s, s.p, dialect
	})
}

// checkWritten writes the rows that wait and compares the whole word index
// with the places.
func checkWritten(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	if err := s.SearchFill().CatchUp(ctx, slog.New(slog.DiscardHandler)); err != nil {
		t.Error(err)
	}
	if err := checkSearchIndex(ctx, s.p.Write); err != nil {
		t.Error(err)
	}
}

// The search cases find the same when the word index is up to date.
func TestSearchWithTheIndexWritten(t *testing.T) {
	storetest.SearchWritten(t, func(t *testing.T) storetest.Store { return openMemory(t) })
}

// A write leaves its row of the word index to the running server, and a
// search is right before it, after a restart, and after it.
func TestSearchBeforeTheIndexIsWritten(t *testing.T) {
	synctest.Test(t, searchBeforeTheIndexIsWritten)
}

func searchBeforeTheIndexIsWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	open := func() *Store {
		s, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	s := open()
	storetest.SearchWaits(t, s, func() (storetest.Store, sqlstore.Querier) {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		s = open()
		return s, s.p
	})
	checkWritten(t, s)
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
		t.Cleanup(func() { checkWritten(t, s) })
		return s, s.p, dialect
	})
}

// Answers don't write the word index, which would double what they cost: the
// rows of their artifacts are written later, once each however many answers
// there are. All of them are found at once.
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
		if n := written(); n != 0 {
			t.Errorf("the new artifacts wrote %d rows of the word index", n)
		}
		checkWritten(t, s)
		before := written()
		if before == 0 {
			t.Fatal("the rows written before the answers were not counted")
		}
		store()
		if n := written() - before; n != 0 {
			t.Errorf("the answers wrote %d rows of the word index", n)
		}
	})
	before := written()
	checkWritten(t, s)
	if n := written() - before; n != 2 {
		t.Errorf("the rows of two artifacts were written %d times", n)
	}
}
