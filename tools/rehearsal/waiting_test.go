package main

import (
	"os"
	"testing"
)

// indexed is a small site with a word index as SQLite's schema has it.
func indexed(t *testing.T) site {
	t.Helper()
	s, err := newSite(t.Context(), t.TempDir(), "indexed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.data(), 0o700); err != nil {
		t.Fatal(err)
	}
	must(t, s, `CREATE TABLE threads (id TEXT PRIMARY KEY, search_key INTEGER, words TEXT)`,
		`INSERT INTO threads VALUES ('a', 1, 'Plan mốc1x'), ('b', 2, 'Other mốc2x'), ('c', 3, 'plan three')`,
		`CREATE VIEW search_docs AS SELECT search_key AS doc, id AS thread_id, words FROM threads`,
		`CREATE TABLE search_read (thread_id TEXT PRIMARY KEY)`, `INSERT INTO search_read VALUES ('a'), ('b'), ('c')`,
		`CREATE VIRTUAL TABLE threads_search USING fts5(words, content = '', contentless_delete = 1, detail = 'none', tokenize = 'ascii', prefix = '2 3')`,
		`INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs`)
	return s
}

func wantWrong(t *testing.T, s site, want int, when string) {
	t.Helper()
	if wrong, all, err := s.indexWrong(t.Context()); wrong != want || all != 3 || err != nil {
		t.Errorf("%s: %d of %d rows are wrong (%v), want %d of 3", when, wrong, all, err, want)
	}
}

func TestAStopLeavesMarksAndTheirRowsMustBeWritten(t *testing.T) {
	s := indexed(t)
	wantWrong(t, s, 0, "as the server wrote it")
	before := read(t, s)
	r := run{marks: []mark{{artifact: "a", word: "mốc1x"}, {artifact: "b", word: "mốc2x"}}}
	if left, err := r.leaveWaiting(t.Context(), s); len(left) != 2 || err != nil {
		t.Fatalf("left %v, %v", left, err)
	}
	stopped := read(t, s)
	if _, open := compareRows(before, stopped).sort(rowRules); len(open) != 1 || open[0].count != 2 || open[0].kind != gained {
		t.Errorf("two marks more: %v", open)
	}
	wantWrong(t, s, 2, "stopped before it wrote two rows")

	// The marks go, but only one row is written: the marks alone would not say so.
	must(t, s, `DELETE FROM search_read WHERE thread_id LIKE 'waiting:%'`, `INSERT INTO threads_search (rowid, words) VALUES (1, 'Plan mốc1x')`)
	if _, open := compareRows(stopped, read(t, s)).sort(rowRules); len(open) != 0 {
		t.Errorf("marks that are done are a problem: %v", open)
	}
	wantWrong(t, s, 1, "one row is still missing")
	must(t, s, `INSERT INTO threads_search (rowid, words) VALUES (2, 'Other mốc2x old')`)
	wantWrong(t, s, 1, "one row has a word too many")

	must(t, s, `DELETE FROM search_read WHERE thread_id = 'c'`)
	if _, open := compareRows(stopped, read(t, s)).sort(rowRules); len(open) != 1 {
		t.Errorf("an artifact that is no longer read is a problem: %v", open)
	}
}
