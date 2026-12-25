package main

import (
	"context"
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

func TestEndlessUntilHoldsOneMigration(t *testing.T) {
	s := oldSite(t)
	must(t, s, endlessUntil(3, time.Now().Add(time.Hour))...)
	must(t, s, `INSERT INTO schema_migrations VALUES (2)`)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := s.exec(ctx, `INSERT INTO schema_migrations VALUES (3)`); err == nil {
		t.Error("version 3 was not held")
	}
	if err := s.at(t.Context(), 2); err != nil {
		t.Error(err)
	}
	past := oldSite(t)
	must(t, past, endlessUntil(3, time.Now().Add(-time.Hour))...)
	must(t, past, `INSERT INTO schema_migrations VALUES (3)`)
}

func TestTheServerSignsInAsAPlainRole(t *testing.T) {
	s := site{name: "live", pg: &postgres{url: "postgres://postgres@127.0.0.1:5432"}}
	u, err := url.Parse(s.database())
	if err != nil || u.User.Username() != plainRole || u.Host != "127.0.0.1:5432" || u.Path != "/live" {
		t.Errorf("the server gets %s (%v)", s.database(), err)
	}
}
