package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"testing"
)

// The words of an artifact are made while no transaction is open, so other
// writes don't wait for a long one. What was read before the transaction and
// changed since is made again in it.
func TestFillMakesWordsBeforeItsTransaction(t *testing.T) {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	defer d.Close()
	ctx := context.Background()
	if err := Migrate(ctx, d, "sqlite"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"t_1", "t_2"} {
		exec(t, d, "sqlite", `INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at) VALUES ('`+id+`', 'o', 's', 'm', 'Plan', 'active', 2, 1, 1)`)
		exec(t, d, "sqlite", `INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at) VALUES ('p`+id+`', 'o', '`+id+`', 1, 't', 'harbour', '', 's', '`+id+`', 1)`)
	}
	inside, before, within := false, 0, 0
	f := NewSearchFill(SQLite, 0, d, func(ctx context.Context, fn func(*sql.Tx) error) error {
		if before == 2 { // the second one is changed between its reading and its turn
			if _, err := d.ExecContext(ctx, `UPDATE posts SET summary = 'dredger'`); err != nil {
				return err
			}
		}
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		inside = true
		defer func() { inside = false }()
		if err := fn(tx); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		return tx.Commit()
	})
	f.words = func(text threadText) []SearchPart {
		if inside {
			within++
		} else {
			before++
		}
		return text.parts()
	}
	if err := f.CatchUp(ctx, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if before != 2 || within != 1 {
		t.Errorf("words were made %d times before a transaction and %d times in one, want 2 and 1", before, within)
	}
	var words string
	if err := d.QueryRowContext(ctx, `SELECT group_concat(words, ' ') FROM (SELECT words FROM search_parts ORDER BY words)`).Scan(&words); err != nil || words != "dredger harbour" {
		t.Errorf("the index holds %q (%v)", words, err)
	}
}
