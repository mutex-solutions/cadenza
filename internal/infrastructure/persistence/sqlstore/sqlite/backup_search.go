package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// checkSearchIndex reports whether the copy's search index (threads_search)
// holds exactly the words of its threads. PRAGMA integrity_check only proves
// the index is whole in itself: a contentless index cannot compare itself
// with the rows it was built from. So this rebuilds the index from threads
// in a temporary table (the copy stays read-only) and compares the two,
// word by thread. A copy from before the index existed has nothing to check.
func checkSearchIndex(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'threads_search'`).Scan(&n); err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	if n == 0 {
		return nil
	}
	index := wordsIndex
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('threads') WHERE name = 'title_words'`).Scan(&n); err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	if n == 0 {
		index = titleIndex
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	defer conn.Close()
	diff, err := searchIndexDiff(ctx, conn, index)
	if err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	if diff > 0 {
		return fmt.Errorf("the database copy is damaged: its search index disagrees with its threads in %d words", diff)
	}
	return nil
}

// searchIndex is how a schema version made its search index: over which
// columns of threads, split by which tokenizer.
type searchIndex struct{ columns, tokenizer string }

var (
	wordsIndex = searchIndex{"title_words, block_words", "ascii"}
	// titleIndex is before migration 33.
	titleIndex = searchIndex{"title, block_names", "unicode61 remove_diacritics 0"}
)

// searchIndexDiff rebuilds the index into temp tables on conn and counts
// the (word, thread) pairs found in only one of the two. The temp tables go
// with the connection.
func searchIndexDiff(ctx context.Context, conn *sql.Conn, index searchIndex) (int, error) {
	for _, stmt := range []string{
		// Same columns and tokenizer as the migration; prefix indexes are
		// left out, as fts5vocab lists whole words only.
		`CREATE VIRTUAL TABLE temp.search_expected USING fts5(
		   ` + index.columns + `, content = '', columnsize = 0, detail = 'none',
		   tokenize = '` + index.tokenizer + `')`,
		`INSERT INTO temp.search_expected (rowid, ` + index.columns + `)
		   SELECT search_key, ` + index.columns + ` FROM main.threads WHERE search_key <> 0`,
		`CREATE VIRTUAL TABLE temp.search_have_words USING fts5vocab(main, threads_search, instance)`,
		`CREATE VIRTUAL TABLE temp.search_want_words USING fts5vocab(temp, search_expected, instance)`,
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return 0, err
		}
	}
	var diff int
	err := conn.QueryRowContext(ctx, `SELECT count(*) FROM (
		  SELECT * FROM (SELECT term, doc FROM temp.search_have_words EXCEPT SELECT term, doc FROM temp.search_want_words)
		  UNION ALL
		  SELECT * FROM (SELECT term, doc FROM temp.search_want_words EXCEPT SELECT term, doc FROM temp.search_have_words))`).Scan(&diff)
	return diff, errors.Join(err, dropSearchCheck(ctx, conn))
}

// dropSearchCheck removes the temp tables, so the pooled connection is
// left as it was found.
func dropSearchCheck(ctx context.Context, conn *sql.Conn) error {
	var errs []error
	for _, t := range []string{"search_have_words", "search_want_words", "search_expected"} {
		if _, err := conn.ExecContext(ctx, "DROP TABLE IF EXISTS temp."+t); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
