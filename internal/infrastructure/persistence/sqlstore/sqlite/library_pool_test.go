// Library reads must not need the one write connection, even with a WITH clause.
package sqlite

import (
	"database/sql"
	"testing"
	"time"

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
	if _, err := lib.ArtifactUpdatesPage(ctx, "me", "session", 0, 10); err != nil {
		t.Errorf("updates needed the writer: %v", err)
	}
}
