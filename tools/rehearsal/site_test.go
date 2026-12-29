package main

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// oldSite is a small SQLite site at schema version 1.
func oldSite(t *testing.T) site {
	t.Helper()
	s, err := newSite(t.Context(), t.TempDir(), "old", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.data(), "sha256"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.data(), "sha256", "ab"), []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	must(t, s, `CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY)`, `INSERT INTO schema_migrations VALUES (1)`,
		`CREATE TABLE threads (owner_id TEXT, id TEXT, title TEXT, PRIMARY KEY (owner_id, id))`,
		`INSERT INTO threads VALUES ('o', 'a', 'Kế hoạch'), ('o', 'b', 'Hai')`,
		`CREATE VIRTUAL TABLE words USING fts5(title)`)
	return s
}

func must(t *testing.T, s site, statements ...string) {
	t.Helper()
	if err := s.exec(t.Context(), statements...); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, s site) tables {
	t.Helper()
	rows, err := s.read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestCompareRowsFindsWhatAnUpgradeLost(t *testing.T) {
	old := oldSite(t)
	was := read(t, old)
	if _, ok := was["words"]; ok || len(was) != 2 {
		t.Fatalf("the search index is no data of its own: %v", was)
	}
	good, err := old.clone(t.Context(), "good")
	if err != nil {
		t.Fatal(err)
	}
	must(t, good, `ALTER TABLE threads ADD COLUMN pages TEXT NOT NULL DEFAULT ''`, `CREATE TABLE receipts (id TEXT)`, `INSERT INTO schema_migrations VALUES (3)`)
	now := read(t, good)
	if d := compareRows(was, now); len(d) != 0 {
		t.Errorf("a new column and a new table are no difference: %+v", d)
	}
	if ran := newVersions(was, now); !slices.Equal(ran, []int64{3}) {
		t.Errorf("ran %v", ran)
	}
	must(t, good, `UPDATE threads SET title = '' WHERE id = 'a'`, `DELETE FROM threads WHERE id = 'b'`, `INSERT INTO threads VALUES ('o', 'c', 'Ba', '')`)
	_, open := compareRows(was, read(t, good)).sort(nil)
	var got []string
	for _, g := range open {
		got = append(got, g.where+" "+g.kind)
	}
	if s := strings.Join(got, ", "); s != "threads.title changed, threads gained, threads lost" {
		t.Errorf("got %s", s)
	}
	if b, err := os.ReadFile(filepath.Join(good.data(), "sha256", "ab")); err != nil || string(b) != "file" {
		t.Errorf("the copy lacks the files: %q %v", b, err)
	}
}

func TestEndlessHoldsOneMigration(t *testing.T) {
	const first, last = `UPDATE threads SET title = 'x'`, `INSERT INTO schema_migrations VALUES (3)`
	for at, held := range map[moment]string{firstChange: first, beforeEnd: last} {
		t.Run(string(at), func(t *testing.T) {
			s := oldSite(t)
			must(t, s, endless(3, 2, at, []string{"threads"})...)
			must(t, s, first, `INSERT INTO schema_migrations VALUES (2)`) // the migration before runs through
			if at == beforeEnd {
				must(t, s, first)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			if err := s.exec(ctx, held); err == nil {
				t.Error("version 3 was not held")
			}
			if err := s.at(t.Context(), 2); err != nil {
				t.Error(err)
			}
			if err := s.endEndless(t.Context()); err != nil {
				t.Fatal(err)
			}
			freed, done := context.WithTimeout(t.Context(), 10*time.Second)
			defer done()
			if err := s.exec(freed, first, last); err != nil {
				t.Errorf("still held: %v", err)
			}
		})
	}
}

func TestEndlessHoldsARowWrittenChangedOrRemoved(t *testing.T) {
	for _, change := range []string{`INSERT INTO threads VALUES ('o', 'c', 'Ba')`, `UPDATE threads SET title = 'x'`, `DELETE FROM threads`} {
		s := oldSite(t)
		must(t, s, endless(2, 1, firstChange, []string{"threads"})...)
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		err := s.exec(ctx, change)
		cancel()
		if err == nil {
			t.Errorf("not held: %s", change)
		}
	}
}

func TestWritingSaysIfAnotherConnectionWrites(t *testing.T) {
	db, err := oldSite(t).open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conns := make([]*sql.Conn, 2)
	for i := range conns {
		if conns[i], err = db.Conn(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer conns[i].Close()
		if err := execAll(t.Context(), conns[i], []string{`PRAGMA busy_timeout = 0`}); err != nil {
			t.Fatal(err)
		}
	}
	if writing(t.Context(), conns[0]) {
		t.Error("nobody writes yet")
	}
	if err := execAll(t.Context(), conns[1], []string{`BEGIN IMMEDIATE`}); err != nil {
		t.Fatal(err)
	}
	if !writing(t.Context(), conns[0]) {
		t.Error("the other connection writes")
	}
}

func TestTheServerSignsInAsAPlainRole(t *testing.T) {
	s := site{name: "live", pg: &postgres{url: "postgres://postgres@127.0.0.1:5432"}}
	u, err := url.Parse(s.database())
	if err != nil || u.User.Username() != plainRole || u.Host != "127.0.0.1:5432" || u.Path != "/live" {
		t.Errorf("the server gets %s (%v)", s.database(), err)
	}
}
