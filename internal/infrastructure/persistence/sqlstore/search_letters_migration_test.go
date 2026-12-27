package sqlstore

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Migration 66 makes the words of titles again, and has the content read
// again: nothing of the old index stays.
func TestSearchLettersMigration(t *testing.T) {
	eachEngine(t, "cadenza_search_letters_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 65); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine,
			`INSERT INTO threads (id, owner_id, session_id, machine_id, title, title_words, block_names, block_words, status, next_seq, created_at, updated_at)
			 VALUES ('t_1', 'o', 's', 'm', '北京会议', '北京会议', '草稿.pdf', '草稿 pdf', 'active', 1, 0, 2), ('t_2', 'o', 's', 'm', 'Kế hoạch', 'kế ke hoạch hoach', '', '', 'active', 1, 0, 1)`,
			`INSERT INTO search_parts (owner_id, thread_id, kind, ref, page_id, page_title, pos, words) VALUES ('o', 't_2', 'text', 'p', '', '', 0, 'stale')`,
			`INSERT INTO search_read (thread_id) VALUES ('t_2')`)
		if engine != "postgres" {
			exec(t, d, engine, `DELETE FROM threads_search`, `INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs`)
		}
		find := func(q string) []string {
			query, args := LibraryPageSQL(dialectOf(engine), "o", library.PageQuery{Filter: library.Filter{Words: library.SearchWords(q)}, Limit: 10})
			return ids(t, d, query, args)
		}
		// The index is asked itself: the library's query needs tables of later migrations.
		if engine != "postgres" {
			var got string
			if err := d.QueryRowContext(ctx, `SELECT group_concat(thread_id) FROM search_docs WHERE doc IN (SELECT rowid FROM threads_search WHERE threads_search MATCH 'stale')`).Scan(&got); err != nil || got != "t_2" {
				t.Fatalf("before the upgrade the old index finds %q, %v", got, err)
			}
		}
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		for q, want := range map[string][]string{"会议": {"t_1"}, "北京": {"t_1"}, "稿": {"t_1"}, "pdf": {"t_1"}, "hoach": {"t_2"}, "kế": {"t_2"}, "stale": nil} {
			if got := find(q); !slices.Equal(got, want) {
				t.Errorf("search %q finds %v, want %v", q, got, want)
			}
		}
		for _, table := range []string{"search_parts", "search_read"} {
			var n int
			if err := d.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
				t.Errorf("%s has %d rows, %v: the content is not read again", table, n, err)
			}
		}
	})
}
