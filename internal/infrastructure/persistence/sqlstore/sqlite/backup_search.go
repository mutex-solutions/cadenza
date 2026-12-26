package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// checkSearchIndex reports whether the copy's search index holds exactly
// the words of the rows it was built from. PRAGMA integrity_check only
// proves an index is whole in itself: a contentless index cannot compare
// itself with its rows. So this rebuilds the index in a temporary table
// (the copy stays read-only) and compares the two, word by row. A copy from
// before there was an index has nothing to check.
func checkSearchIndex(ctx context.Context, db *sql.DB) error {
	index, err := searchIndexOf(ctx, db)
	if err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	if index == nil {
		return nil
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	defer conn.Close()
	diff, err := searchIndexDiff(ctx, conn, *index)
	if err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	if diff > 0 {
		return fmt.Errorf("the database copy is damaged: its search index disagrees with its artifacts in %d words", diff)
	}
	return nil
}

// searchIndex is how a schema version made the index threads_search: from
// which rows, numbered by key, over which columns, split by which tokenizer.
// late lists the keys whose rows are out of date, which the server knows and
// writes again (sqlstore/searchwaiting.go).
type searchIndex struct{ rows, key, columns, tokenizer, late string }

// noneLate is no key: before the content was indexed, no row was ever late.
const noneLate = `SELECT NULL WHERE 0`

// searchIndexes are the versions, the newest first, each with a query that
// counts what only it and later ones have.
var searchIndexes = []struct {
	has   string
	index searchIndex
}{
	// Since migration 65 the title and the content together.
	{`SELECT count(*) FROM sqlite_schema WHERE type = 'view' AND name = 'search_docs'`, searchIndex{"search_docs", "doc", "words", "ascii", sqlstore.WaitingKeys}},
	{`SELECT count(*) FROM pragma_table_info('threads') WHERE name = 'title_words'`, searchIndex{"threads", "search_key", "title_words, block_words", "ascii", noneLate}},
	// Before migration 33.
	{`SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'threads_search'`,
		searchIndex{"threads", "search_key", "title, block_names", "unicode61 remove_diacritics 0", noneLate}},
}

// searchIndexOf is how the copy's index was made; nil when it has none.
func searchIndexOf(ctx context.Context, db *sql.DB) (*searchIndex, error) {
	for _, v := range searchIndexes {
		var n int
		if err := db.QueryRowContext(ctx, v.has).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			return &v.index, nil
		}
	}
	return nil, nil
}

// searchIndexDiff rebuilds the index into temp tables on conn and counts
// the (word, row) pairs found in only one of the two. The temp tables go
// with the connection.
func searchIndexDiff(ctx context.Context, conn *sql.Conn, index searchIndex) (int, error) {
	for _, stmt := range []string{
		// Same columns and tokenizer as the migration; prefix indexes are
		// left out, as fts5vocab lists whole words only.
		`CREATE VIRTUAL TABLE temp.search_expected USING fts5(
		   ` + index.columns + `, content = '', columnsize = 0, detail = 'none',
		   tokenize = '` + index.tokenizer + `')`,
		`INSERT INTO temp.search_expected (rowid, ` + index.columns + `)
		 SELECT ` + index.key + `, ` + index.columns + ` FROM main.` + index.rows + ` WHERE ` + index.key + ` <> 0`,
		`CREATE VIRTUAL TABLE temp.search_have_words USING fts5vocab(main, threads_search, instance)`,
		`CREATE VIRTUAL TABLE temp.search_want_words USING fts5vocab(temp, search_expected, instance)`,
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return 0, errors.Join(err, dropSearchCheck(ctx, conn))
		}
	}
	var diff int
	err := conn.QueryRowContext(ctx, `SELECT count(*) FROM (
		  SELECT * FROM (SELECT term, doc FROM temp.search_have_words EXCEPT SELECT term, doc FROM temp.search_want_words)
		  UNION ALL
		  SELECT * FROM (SELECT term, doc FROM temp.search_want_words EXCEPT SELECT term, doc FROM temp.search_have_words))
		WHERE doc NOT IN (`+index.late+`)`).Scan(&diff)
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
