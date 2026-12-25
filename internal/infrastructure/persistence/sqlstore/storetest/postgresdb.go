// A PostgreSQL database of a test's own, next to the one the tests are given.

package storetest

import (
	"crypto/rand"
	"database/sql"
	"net/url"
	"strings"
	"testing"
)

// PostgresName is a name nothing else on the server has, so two test runs on one server
// never meet and nothing that was there before is touched.
func PostgresName(prefix string) string { return prefix + "_" + strings.ToLower(rand.Text()) }

// PostgresExec runs statements on the server at admin and closes the connection.
func PostgresExec(t testing.TB, admin string, statements ...string) {
	t.Helper()
	db, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range statements {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// PostgresDB makes a database on the server at admin, drops it when the test ends, and
// returns its address. options follow CREATE DATABASE <name>.
func PostgresDB(t testing.TB, admin, options string) *url.URL {
	t.Helper()
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	name := PostgresName("cadenza_test")
	PostgresExec(t, admin, "CREATE DATABASE "+name+" "+options)
	t.Cleanup(func() { PostgresExec(t, admin, "DROP DATABASE "+name+" WITH (FORCE)") })
	u.Path = "/" + name
	return u
}
