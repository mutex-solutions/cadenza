package main

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// SQLite's word index is written a moment after the text (sqlstore/searchwaiting.go).
// A server that is stopped meanwhile leaves marks, rows of search_read, and the
// next one writes the rows they stand for. How many a stop leaves is chance, so
// the rehearsal leaves some each time: a search must find these artifacts from
// the new server's first answer on.

// waitingMark begins the row of search_read for an artifact whose row of the
// index is out of date.
const waitingMark = "waiting:"

// leftWaiting is how many of the artifacts with a mark of their own are left so.
const leftWaiting = 150

var writtenSince = rule{where: regexp.MustCompile(`^` + searchRead + `$`), kind: lost,
	when: func(d difference) bool {
		id, _ := d.row["thread_id"].(string)
		return strings.HasPrefix(id, waitingMark)
	},
	why: "the row of the word index that waited is written; that it holds its words is checked apart"}

// leaveWaiting takes the rows of some artifacts out of the index of a stopped
// server and marks them, as if it had stopped before it wrote them. It returns
// the words that are only in those.
func (r *run) leaveWaiting(ctx context.Context, s site) ([]mark, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	names, err := tableNames(ctx, db, s.engine())
	if err != nil || s.pg != nil || !slices.Contains(names, searchRead) {
		return nil, err
	}
	some := spread(r.marks, leftWaiting)
	for _, m := range some {
		for _, q := range []string{`DELETE FROM threads_search WHERE rowid = (SELECT search_key FROM threads WHERE id = ?)`,
			`INSERT INTO ` + searchRead + ` (thread_id) VALUES ('` + waitingMark + `' || ?) ON CONFLICT DO NOTHING`} {
			if _, err := db.ExecContext(ctx, q, m.artifact); err != nil {
				return nil, err
			}
		}
	}
	return some, nil
}

// waits counts the artifacts whose row of the index is out of date.
func waits(ctx context.Context, db *sql.DB) (n int, err error) {
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM `+searchRead+` WHERE thread_id LIKE '`+waitingMark+`%'`).Scan(&n)
	return n, err
}

// findsWaiting searches a server that just started for what the one before it
// left waiting, and says how long it takes until nothing waits.
func (r *run) findsWaiting(ctx context.Context, s site, srv *server, left []mark) error {
	if len(left) == 0 {
		return nil
	}
	db, err := s.open()
	if err != nil {
		return err
	}
	defer db.Close()
	at, err := waits(ctx, db)
	if err != nil {
		return err
	}
	r.findsMarks(ctx, left, fmt.Sprintf("at the first answer, when %d artifacts waited for their row of the index", at))
	if err := r.allRead(ctx, s, srv); err != nil {
		return err
	}
	r.report.say("nothing waited any more %s after the start", time.Since(srv.started).Round(100*time.Millisecond))
	r.findsMarks(ctx, left, "when nothing waited any more")
	return nil
}

// indexWrong counts the artifacts whose row of SQLite's word index doesn't hold
// exactly the words of their title and places. It makes the index anew beside
// the server's, in tables only this connection sees.
func (s site) indexWrong(ctx context.Context) (wrong, all int, err error) {
	db, err := s.open()
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := execAll(ctx, db, []string{
		`CREATE VIRTUAL TABLE temp.rehearsal_right USING fts5(words, content = '', contentless_delete = 1, detail = 'none', tokenize = 'ascii')`,
		`INSERT INTO temp.rehearsal_right (rowid, words) SELECT doc, words FROM search_docs`,
		`CREATE VIRTUAL TABLE temp.rehearsal_want USING fts5vocab(temp, rehearsal_right, instance)`,
		`CREATE VIRTUAL TABLE temp.rehearsal_have USING fts5vocab(main, threads_search, instance)`,
		`CREATE TEMP TABLE rehearsal_wants AS SELECT DISTINCT doc, term FROM temp.rehearsal_want`,
		`CREATE TEMP TABLE rehearsal_has AS SELECT DISTINCT doc, term FROM temp.rehearsal_have`,
	}); err != nil {
		return 0, 0, err
	}
	err = db.QueryRowContext(ctx, `SELECT (SELECT count(DISTINCT doc) FROM (
  SELECT * FROM (SELECT doc, term FROM rehearsal_wants EXCEPT SELECT doc, term FROM rehearsal_has)
  UNION ALL SELECT * FROM (SELECT doc, term FROM rehearsal_has EXCEPT SELECT doc, term FROM rehearsal_wants))),
(SELECT count(*) FROM search_docs)`).Scan(&wrong, &all)
	return wrong, all, err
}
