package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// The report of unused files reads the database of a server that is open and
// writing, as cadenza-server unused-files does.
func TestLeftovers(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	storetest.Leftovers(t, func(t *testing.T) (storetest.Store, files.ReadTraces) {
		reset(t, url)
		s, err := Open(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s, func(ctx context.Context, also []string) (files.Traces, error) { return ReadFileTraces(ctx, url, also) }
	})
}

// The whole database is read as it was at one moment.
func TestFileTracesReadOneMoment(t *testing.T) {
	ctx := context.Background()
	link := os.Getenv("CADENZA_TEST_POSTGRES")
	if link == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, link)
	s, err := Open(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := openDB(link, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storetest.LeftoversSnapshot(t, s.p.Write, dialect, func(read func(sqlstore.Querier) error) error {
		return sqlstore.Snapshot(ctx, db, dialect, "postgres", read)
	})
}
