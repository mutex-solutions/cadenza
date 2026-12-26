package main

import (
	"strings"
	"testing"
)

// upgradedSite is a small site with what every upgrade leaves: rows, an index and SQLite's search index.
func upgradedSite(t *testing.T) site {
	t.Helper()
	s := reading(t)
	must(t, s, `CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY)`, `INSERT INTO schema_migrations VALUES (1)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT)`, `INSERT INTO settings VALUES ('health_checked_at', '1'), ('secret', 'a')`,
		`CREATE INDEX threads_time ON threads (updated_at)`,
		`CREATE VIRTUAL TABLE threads_search USING fts5(words, content = '', contentless_delete = 1, detail = 'none', tokenize = 'ascii')`,
		`INSERT INTO threads_search (rowid, words) VALUES (1, 'plan checkout')`)
	return s
}

func readWhole(t *testing.T, s site) tables {
	t.Helper()
	all, err := s.readAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestAKilledUpgradeMustEndExactlyAsAnUndisturbedOne(t *testing.T) {
	for name, c := range map[string]struct{ change, says string }{
		"a doubled place with words":    {`INSERT INTO search_parts SELECT 99, thread_id, words FROM search_parts WHERE key = 7`, "search_parts gained"},
		"a place with words lost":       {`DELETE FROM search_parts WHERE key = 7`, "search_parts lost"},
		"an artifact not read":          {`DELETE FROM search_read`, "search_read lost"},
		"a value changed":               {`UPDATE threads SET updated_at = 5 WHERE id = 'old'`, "threads.updated_at changed"},
		"a setting changed":             {`UPDATE settings SET value = 'b' WHERE key = 'secret'`, "settings.value changed"},
		"a word missing in the index":   {`INSERT OR REPLACE INTO threads_search (rowid, words) VALUES (1, 'plan')`, "the search index lost"},
		"an index missing":              {`DROP INDEX threads_time`, "the schema lost"},
		"a table left behind":           {`CREATE TABLE made_words (thread_id TEXT)`, "made_words gained"},
		"a column too many":             {`ALTER TABLE threads ADD COLUMN extra TEXT`, "threads.extra gained"},
		"the versions are not the same": {`INSERT INTO schema_migrations VALUES (2)`, "it ended at [1 2], not at [1]"},
	} {
		t.Run(name, func(t *testing.T) {
			s := upgradedSite(t)
			whole := readWhole(t, s)
			if err := s.sameAs(t.Context(), whole, volatileRows); err != nil {
				t.Fatalf("nothing changed: %v", err)
			}
			must(t, s, c.change)
			if err := s.sameAs(t.Context(), whole, volatileRows); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("got %v, want %q", err, c.says)
			}
		})
	}
}

func TestWhatNeedNotBeTheSameAfterAKill(t *testing.T) {
	s := upgradedSite(t)
	whole := readWhole(t, s)
	must(t, s, `UPDATE settings SET value = '2' WHERE key = 'health_checked_at'`, `UPDATE search_parts SET key = key + 100`,
		`CREATE TABLE rehearsal_hold (n BIGINT)`)
	if err := s.sameAs(t.Context(), whole, volatileRows); err != nil {
		t.Error(err)
	}
}

func TestTablesNothingFilledGetRowsAndTheOthersNone(t *testing.T) {
	s := upgradedSite(t)
	must(t, s, `CREATE TABLE share_invites (id TEXT PRIMARY KEY, used BOOLEAN NOT NULL, tries BIGINT NOT NULL, ends_at BIGINT NOT NULL, hash BLOB)`,
		`CREATE TABLE signin_settings (id BIGINT PRIMARY KEY CHECK (id = 1), code TEXT NOT NULL)`)
	if err := s.fillRest(t.Context()); err != nil {
		t.Fatal(err)
	}
	all := read(t, s)
	if len(all["share_invites"].rows) != restRows || len(all["signin_settings"].rows) != 1 || len(all["threads"].rows) != 3 || len(all.empty()) != 0 {
		t.Errorf("%d invites, %d threads, still empty: %v", len(all["share_invites"].rows), len(all["threads"].rows), all.empty())
	}
}
