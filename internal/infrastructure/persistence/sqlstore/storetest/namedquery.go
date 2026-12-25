package storetest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var sqlcArg = regexp.MustCompile(`sqlc\.n?arg\(\w+\)`)

// NamedQuery is the statement called name in the queries folder's file, as
// the stores run it, with value in place of every argument: for a test
// that asks the database how it would run it. The test's folder is a
// store's (sqlstore/sqlite or sqlstore/postgres).
func NamedQuery(t *testing.T, file, name, value string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "queries", file))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(b), "-- name: "+name+" :")
	if !found {
		t.Fatalf("%s has no statement %s", file, name)
	}
	_, body, _ := strings.Cut(rest, "\n")
	body, _, _ = strings.Cut(body, ";")
	return sqlcArg.ReplaceAllString(body, value)
}
