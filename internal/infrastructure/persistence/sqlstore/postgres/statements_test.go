package postgres

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Package db holds SQLite's SQL; a query without Postgres's would send that
// to Postgres or nothing at all.
func TestEveryQueryHasPostgresSQL(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "queries", "*.sql"))
	must(t, err)
	named := regexp.MustCompile(`(?m)^-- name: (\w+) :\w+`)
	n := 0
	for _, path := range files {
		b, err := os.ReadFile(path)
		must(t, err)
		for _, m := range named.FindAllStringSubmatch(string(b), -1) {
			n++
			if got := named.FindStringSubmatch(statement(m[1])); got == nil || got[1] != m[1] {
				t.Errorf("%s: Postgres has no SQL for %s; run `make gen`", filepath.Base(path), m[1])
			}
		}
	}
	if n < 400 {
		t.Fatalf("found only %d queries", n)
	}
}

func TestReplyGrantsLockInOrder(t *testing.T) {
	query := strings.Join(strings.Fields(statement("ReplyGrantsFor")), " ")
	if !strings.HasSuffix(query, "ORDER BY g.created_at, g.id FOR UPDATE OF g") {
		t.Fatal("reply grants must be locked in order before removing links")
	}
}
