package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

const wordsBatch = 500

// goSteps are what a migration needs from Go, by its file's name without
// the version. A step runs just before the file, in the same transaction.
var goSteps = map[string]func(ctx context.Context, tx *sql.Tx, engine string) error{
	"search_words.sql":   makeWords,
	"search_letters.sql": makeWords,
	"file_index.sql":     findFiles,
	"people_search.sql":  makePeopleWords,
}

// makeWords fills made_words, which the file reads and drops, with every
// thread's search words. Not a TEMP table: Postgres may refuse the role one.
func makeWords(ctx context.Context, tx *sql.Tx, engine string) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE made_words (thread_id TEXT PRIMARY KEY, title_words TEXT NOT NULL, block_words TEXT NOT NULL)`); err != nil {
		return err
	}
	for after := ""; ; {
		rows, last, err := readWords(ctx, tx, engine, after)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := writeWords(ctx, tx, engine, rows); err != nil {
			return err
		}
		after = last
	}
}

// readWords makes the words of the next threads after an id: the id, the
// title's words and the block names' for each, in one list.
func readWords(ctx context.Context, tx *sql.Tx, engine, after string) (values []any, last string, err error) {
	rows, err := tx.QueryContext(ctx, rebind(engine, fmt.Sprintf(`SELECT id, title, block_names FROM threads WHERE id > ? ORDER BY id LIMIT %d`, wordsBatch)), after)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	for rows.Next() {
		var title, blocks string
		if err := rows.Scan(&last, &title, &blocks); err != nil {
			return nil, "", err
		}
		values = append(values, last, searchtext.Index(title), searchtext.Index(blocks))
	}
	return values, last, rows.Err()
}

func writeWords(ctx context.Context, tx *sql.Tx, engine string, values []any) error {
	d := SQLite
	if engine == "postgres" {
		d = Postgres
	}
	marks := make([]string, 0, len(values)/3)
	for n := 1; n <= len(values); n += 3 {
		marks = append(marks, "("+placeholder(d, n)+", "+placeholder(d, n+1)+", "+placeholder(d, n+2)+")")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO made_words (thread_id, title_words, block_words) VALUES `+strings.Join(marks, ", "), values...) //nolint:gosec // only placeholders are joined; values are bound
	return err
}
