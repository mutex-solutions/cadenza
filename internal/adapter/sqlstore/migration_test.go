package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 3 fills the counts of threads that existed before it.
func TestThreadCountsMigrationBackfills(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	defer d.Close()
	if err := migrateTo(ctx, d, "sqlite", 2); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at)
		 VALUES ('t_1', 'o', 's', 'm', 'a', 'open', 3, 0, 0), ('t_2', 'o', 's', 'm', 'b', 'open', 1, 0, 0)`,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
		 VALUES ('p_1', 'o', 't_1', 1, '', '', '', 's', 'r1', 0), ('p_2', 'o', 't_1', 2, '', '', '', 's', 'r2', 0)`,
		`INSERT INTO questions (id, owner_id, thread_id, post_id, session_id, text, text_html, choices, waiting, notify_title,
		   status, replaced_by, retry_id, created_at)
		 VALUES ('q_1', 'o', 't_1', '', 's', '', '', '', false, '', 'open', '', 'r1', 0),
		        ('q_2', 'o', 't_1', '', 's', '', '', '', false, '', 'answered', '', 'r2', 0)`,
	} {
		if _, err := d.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, d, "sqlite"); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"t_1": {2, 1}, "t_2": {0, 0}}
	for id, w := range want {
		var posts, open int
		if err := d.QueryRowContext(ctx, `SELECT post_count, open_questions FROM threads WHERE id = ?`, id).Scan(&posts, &open); err != nil {
			t.Fatal(err)
		}
		if posts != w[0] || open != w[1] {
			t.Errorf("%s: %d posts, %d open questions; want %d, %d", id, posts, open, w[0], w[1])
		}
	}
}
