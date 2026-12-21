package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Each thread counts its posts that are only a question, on both engines:
// the count follows posts as they are written and deleted.
func TestThreadsCountTheirQuestionPosts(t *testing.T) {
	eachEngine(t, "cadenza_question_posts_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		exec := func(q string) {
			t.Helper()
			if _, err := d.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		want := func(posts, questions int) {
			t.Helper()
			var p, q int
			if err := d.QueryRowContext(ctx, `SELECT post_count, question_posts FROM threads WHERE id = 't_1'`).Scan(&p, &q); err != nil {
				t.Fatal(err)
			}
			if p != posts || q != questions {
				t.Fatalf("%d posts, %d of them questions; want %d, %d", p, q, posts, questions)
			}
		}
		exec(`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at)
		 VALUES ('t_1', 'o', 's', 'm', 'a', 'open', 4, 0, 0)`)
		want(0, 0)
		exec(`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at, question)
		 VALUES ('p_1', 'o', 't_1', 1, '', '', '', 's', 'r1', 0, TRUE), ('p_2', 'o', 't_1', 2, '', '', '', 's', 'r2', 0, FALSE),
		        ('p_3', 'o', 't_1', 3, '', '', '', 's', 'r3', 0, TRUE)`)
		want(3, 2)
		exec(`DELETE FROM posts WHERE id = 'p_1'`)
		want(2, 1)
		exec(`DELETE FROM posts WHERE id = 'p_2'`)
		want(1, 1)
		// A post that does not say is work, not a question.
		exec(`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
		 VALUES ('p_4', 'o', 't_1', 4, '', '', '', 's', 'r4', 0)`)
		want(2, 1)
	})
}
