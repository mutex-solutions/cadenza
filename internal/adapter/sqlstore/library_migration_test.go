package sqlstore

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/library"
)

// Migration 4 fills block_names and the search index for threads that
// existed before it, skips JSON it can't read, and from then on the trigger
// and the index follow new attachments and new titles, on both engines.
func TestLibraryMigrationBackfillsSearch(t *testing.T) {
	eachEngine(t, "cadenza_library_migration_test", testLibraryBackfill)
}

func testLibraryBackfill(t *testing.T, d *sql.DB, engine string) {
	ctx := context.Background()
	if err := migrateTo(ctx, d, engine, 3); err != nil {
		t.Fatal(err)
	}
	exec(t, d, engine,
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at)
		 VALUES ('t_1', 'o', 's', 'm', 'Fix checkout', 'active', 3, 0, 1), ('t_2', 'o', 's', 'm', 'Nightly', 'active', 2, 0, 2)`,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
		 VALUES ('p_1', 'o', 't_1', 1, '', '', '', 's', 'r1', 0), ('p_2', 'o', 't_1', 2, '', '', '', 's', 'r2', 0),
		        ('p_3', 'o', 't_2', 1, '', '', '', 's', 'r3', 0)`,
		`INSERT INTO attachments (post_id, idx, template, version, data, view, file)
		 VALUES ('p_1', 0, 'bug-fix', 1, '{"root_cause":"x"}', '', ''),
		        ('p_2', 0, 'bug-fix', 1, '{"root_cause":"y"}', '', ''),
		        ('p_2', 1, '', 0, '', '', '{"sha256":"ab","name":"shot.png"}'),
		        ('p_3', 0, 'plan', 1, 'not json', '', '{broken')`)
	if err := Migrate(ctx, d, engine); err != nil {
		t.Fatal(err)
	}
	wantBlocks(t, d, engine, map[string]string{"t_1": "bug-fix root_cause shot.png", "t_2": "plan"})

	exec(t, d, engine,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
		 VALUES ('p_4', 'o', 't_2', 2, '', '', '', 's', 'r4', 0)`,
		`INSERT INTO attachments (post_id, idx, template, version, data, view, file)
		 VALUES ('p_4', 0, 'plan', 1, '{"steps":[]}', '', ''), ('p_4', 1, 'plan', 1, '{"steps":[1]}', '', '')`,
		`UPDATE threads SET title = 'Renamed report' WHERE id = 't_2'`)
	wantBlocks(t, d, engine, map[string]string{"t_1": "bug-fix root_cause shot.png", "t_2": "plan plan steps"})

	for q, want := range map[string][]string{
		"fix": {"t_1"}, "check": {"t_1"}, "root": {"t_1"}, "shot": {"t_1"}, "png": {"t_1"}, "bug fix": {"t_1"},
		"steps": {"t_2"}, "renamed": {"t_2"}, "report": {"t_2"}, "nightly": nil, "plan": {"t_2"}, "broken": nil,
	} {
		query, args := LibraryPageSQL(dialectOf(engine), "o", library.PageQuery{Filter: library.Filter{Words: library.SearchWords(q)}, Limit: 10})
		if got := ids(t, d, query, args); !slices.Equal(got, want) {
			t.Errorf("search %q: %v, want %v", q, got, want)
		}
	}
}

func dialectOf(engine string) Dialect {
	if engine == "postgres" {
		return Postgres
	}
	return SQLite
}

func exec(t *testing.T, d *sql.DB, engine string, queries ...string) {
	t.Helper()
	for _, q := range queries {
		if _, err := d.ExecContext(context.Background(), rebind(engine, q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func wantBlocks(t *testing.T, d *sql.DB, engine string, want map[string]string) {
	t.Helper()
	for id, w := range want {
		var got string
		if err := d.QueryRowContext(context.Background(), rebind(engine, `SELECT block_names FROM threads WHERE id = ?`), id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("%s block names %q, want %q", id, got, w)
		}
	}
}

func ids(t *testing.T, d *sql.DB, query string, args []any) []string {
	t.Helper()
	rows, err := d.QueryContext(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		var id string
		vals[0] = &id
		for i := 1; i < len(cols); i++ {
			vals[i] = new(any)
		}
		if err := rows.Scan(vals...); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
