package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The search words migration stopped part way leaves the database as it
// was, runs whole the next time, and does nothing the time after.
func TestSearchWordsMigrationResumes(t *testing.T) {
	eachEngine(t, "cadenza_search_words_test", testSearchWordsResume)
}

func testSearchWordsResume(t *testing.T, d *sql.DB, engine string) {
	ctx := context.Background()
	ms, err := migrations(schemaFS, engine)
	if err != nil {
		t.Fatal(err)
	}
	var m migration
	for _, x := range ms {
		if strings.HasSuffix(x.name, "_search_words.sql") {
			m = x
		}
	}
	if err := MigrateTo(ctx, d, engine, m.version-1); err != nil {
		t.Fatal(err)
	}
	const threads = 2*wordsBatch + 1 // more than one batch, the last not full
	rows := make([]string, threads)
	for i := range rows {
		rows[i] = fmt.Sprintf(`('t_%d', 'o', 's', 'm', 'Kế hoạch %d', 'plan', 'active', 1, %d, %d)`, i, i, i, i)
	}
	exec(t, d, engine, `INSERT INTO threads (id, owner_id, session_id, machine_id, title, block_names, status, next_seq, created_at, updated_at)
		VALUES `+strings.Join(rows, ", "))

	stopped := m
	stopped.body = append([]byte(nil), m.body...)
	stopped.body = append(stopped.body, "\nSELECT no_such_column FROM threads;"...)
	if err := apply(ctx, d, engine, stopped, false, stepWait); err == nil {
		t.Fatal("the migration must fail")
	}
	if v, err := SchemaVersion(ctx, d); err != nil || v != m.version-1 {
		t.Fatalf("after a failed migration: version %d, %v", v, err)
	}
	for range 2 {
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		for q, want := range map[string]int{"ke hoach": threads, "kế": threads, "plan": threads, "1000": 1} {
			query, args := LibraryPageSQL(dialectOf(engine), "o", library.PageQuery{Filter: library.Filter{Words: library.SearchWords(q)}, Limit: 2 * threads})
			if got := len(ids(t, d, query, args)); got != want {
				t.Errorf("search %q finds %d, want %d", q, got, want)
			}
		}
	}
}
