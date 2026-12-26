package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A search inside the content reads its index, also for a word that every
// artifact has: making the words of every row again takes about 0.1 ms each.
func TestContentSearchReadsItsIndex(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	const insert = `INSERT INTO search_parts (owner_id, thread_id, kind, ref, page_id, page_title, pos, words)
SELECT 'o', 't_' || n, 'text', 'p', '', '', 0, '文件 ' || `
	for name, rows := range map[string]string{
		"short texts": insert + `n FROM generate_series(1, 2000) n`,
		// Postgres keeps long ones beside the table, which makes it look quick to read.
		"long texts": insert + `(SELECT string_agg(md5(n || ' ' || m), ' ') FROM generate_series(1, 100) m) FROM generate_series(1, 500) n`,
	} {
		t.Run(name, func(t *testing.T) {
			reset(t, url)
			s, err := Open(context.Background(), url)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, q := range []string{rows, `ANALYZE search_parts`} {
				if _, err := s.p.ExecContext(context.Background(), q); err != nil {
					t.Fatal(err)
				}
			}
			if p := searchPlan(t, s, "文件"); !strings.Contains(p, "Bitmap Index Scan on search_parts_words") {
				t.Errorf("the search does not read its index:\n%s", p)
			}
		})
	}
}

// searchPlan is how Postgres means to read the library page of a search.
func searchPlan(t *testing.T, s *Store, word string) string {
	t.Helper()
	query, args := sqlstore.LibraryPageSQL(sqlstore.Postgres, "o", library.PageQuery{Filter: library.Filter{Words: []string{word}}, Limit: 50})
	rows, err := s.p.QueryContext(context.Background(), "EXPLAIN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(&plan, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return plan.String()
}
