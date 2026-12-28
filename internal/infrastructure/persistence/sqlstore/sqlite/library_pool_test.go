// Library reads must not need the one write connection, even with a WITH clause.
package sqlite

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestLibraryReadsUseReaderPool(t *testing.T) {
	s := openMemory(t)
	writer, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	p := sqlstore.SerialWriter(writer, s.p.Read, 1)
	lib := store.New(p, store.Engine{Dialect: dialect}).Library()
	ctx := t.Context()
	if _, err := lib.LibraryRowFacts(ctx, "me", []string{"mine"}, time.Time{}); err != nil {
		t.Fatalf("owned rows: %v", err)
	}
	key := library.OriginalKey{Owner: "other", ID: "shared"}
	if _, err := lib.LibraryRowFacts(ctx, "me", []string{"mine"}, time.Time{}, key); err != nil {
		t.Errorf("shared rows needed the writer: %v", err)
	}
	if _, err := lib.ArtifactUpdates(ctx, permissiondomain.Viewer{Owner: "me", MachineID: "machine", SessionID: "session"}, 10); err != nil {
		t.Errorf("updates needed the writer: %v", err)
	}
}

// A first page reads its rows and counts in parallel. Hold all the readers
// at once to reproduce a burst without depending on goroutine scheduling.
func TestLibraryBurstReusesReaders(t *testing.T) {
	s, _ := openFile(t)
	db := s.p.Read
	before := db.Stats()
	readers := make([]*sql.Conn, before.MaxOpenConnections)
	for i := range readers {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		readers[i] = c
	}
	for _, c := range readers {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if lost := db.Stats().MaxIdleClosed - before.MaxIdleClosed; lost != 0 {
		t.Fatalf("next library burst must reopen %d of %d readers", lost, len(readers))
	}
}

// The count and copy queries visit many pages. File readers should be able
// to read them directly rather than competing for SQLite's page mutex.
func TestLibraryReadersMapDatabasePages(t *testing.T) {
	if strconv.IntSize == 32 {
		if strings.Contains(dsnFor("library.db", roleReader), "mmap_size") {
			t.Fatal("large mapping on a small address space")
		}
		return
	}
	s, _ := openFile(t)
	var size int64
	if err := s.p.Read.QueryRowContext(t.Context(), "PRAGMA mmap_size").Scan(&size); err != nil {
		t.Fatal(err)
	}
	if size == 0 {
		t.Fatal("library readers copy every page through SQLite's shared page mutex")
	}
}
