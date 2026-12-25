package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// checkSearchIndex reports whether the copy's search indexes hold exactly
// the words of the rows they were built from: threads_search of its threads,
// and search_parts_fts of its search_parts. PRAGMA integrity_check only
// proves an index is whole in itself: a contentless index cannot compare
// itself with its rows. So this rebuilds each index in a temporary table
// (the copy stays read-only) and compares the two, word by row. A copy from
// before an index existed has nothing to check for it.
func checkSearchIndex(ctx context.Context, db *sql.DB) error {
	has := func(query string) (bool, error) {
		var n int
		err := db.QueryRowContext(ctx, query).Scan(&n)
		return n > 0, err
	}
	var indexes []searchIndex
	for _, c := range []struct {
		index searchIndex
		when  string
		// older is the index to check instead when the copy is from before this one.
		older *searchIndex
		since string
	}{
		{index: wordsIndex, when: `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'threads_search'`, older: &titleIndex,
			since: `SELECT count(*) FROM pragma_table_info('threads') WHERE name = 'title_words'`},
		{index: partsIndex, when: `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'search_parts_fts'`},
	} {
		ok, err := has(c.when)
		if err != nil {
			return fmt.Errorf("check the search index: %w", err)
		}
		if !ok {
			continue
		}
		index := c.index
		if c.older != nil {
			if ok, err = has(c.since); err != nil {
				return fmt.Errorf("check the search index: %w", err)
			} else if !ok {
				index = *c.older
			}
		}
		indexes = append(indexes, index)
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("check the search index: %w", err)
	}
	defer conn.Close()
	for _, index := range indexes {
		diff, err := searchIndexDiff(ctx, conn, index)
		if err != nil {
			return fmt.Errorf("check the search index: %w", err)
		}
		if diff > 0 {
			return fmt.Errorf("the database copy is damaged: its search index disagrees with its %s in %d words", index.rows, diff)
		}
	}
	return nil
}

// searchIndex is how a schema version made a search index: its name, the
// table and row number it is built from, over which columns, split by which
// tokenizer.
type searchIndex struct {
	name, rows, key, columns, tokenizer string
	// from, when set, is the query giving each index row's number and
	// columns, for an index that is not one row per row of the table.
	from string
}

var (
	wordsIndex = searchIndex{"threads_search", "threads", "search_key", "title_words, block_words", "ascii", ""}
	// titleIndex is before migration 33.
	titleIndex = searchIndex{"threads_search", "threads", "search_key", "title, block_names", "unicode61 remove_diacritics 0", ""}
	// partsIndex is search inside the content: one row per artifact, with
	// the words of all its places.
	partsIndex = searchIndex{"search_parts_fts", "search_parts", "", "words", "ascii", `SELECT t.search_key, group_concat(p.words, ' ') FROM main.threads t
		   JOIN main.search_parts p ON p.owner_id = t.owner_id AND p.thread_id = t.id
		   WHERE t.search_key <> 0 GROUP BY t.search_key`}
)

// searchIndexDiff rebuilds the index into temp tables on conn and counts
// the (word, row) pairs found in only one of the two. The temp tables go
// with the connection.
func searchIndexDiff(ctx context.Context, conn *sql.Conn, index searchIndex) (int, error) {
	from := index.from
	if from == "" {
		from = `SELECT ` + index.key + `, ` + index.columns + ` FROM main.` + index.rows + ` WHERE ` + index.key + ` <> 0`
	}
	for _, stmt := range []string{
		// Same columns and tokenizer as the migration; prefix indexes are
		// left out, as fts5vocab lists whole words only.
		`CREATE VIRTUAL TABLE temp.search_expected USING fts5(
		   ` + index.columns + `, content = '', columnsize = 0, detail = 'none',
		   tokenize = '` + index.tokenizer + `')`,
		`INSERT INTO temp.search_expected (rowid, ` + index.columns + `) ` + from,
		`CREATE VIRTUAL TABLE temp.search_have_words USING fts5vocab(main, ` + index.name + `, instance)`,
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
