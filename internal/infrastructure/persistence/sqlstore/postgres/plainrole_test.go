package postgres

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// openPlainRole makes a database owned by a role that is not a superuser,
// and returns the address that signs in as that role. A server should run
// this way: a superuser reads every other database on the same server. Both
// are the test's own and go when it ends.
func openPlainRole(t *testing.T) (dsn string) {
	t.Helper()
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	role := storetest.PostgresName("cadenza_test_role")
	storetest.PostgresExec(t, admin, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD 'plain-role-test'")
	t.Cleanup(func() { storetest.PostgresExec(t, admin, "DROP ROLE "+role) })
	u := storetest.PostgresDB(t, admin, "OWNER "+role)
	storetest.PostgresExec(t, admin, "REVOKE ALL ON DATABASE "+u.Path[1:]+" FROM PUBLIC")
	u.User = url.UserPassword(role, "plain-role-test")
	return u.String()
}

// Two runs on one server each have their own database and role, and leave
// neither behind.
func TestPlainRoleDatabasesDoNotMeet(t *testing.T) {
	var made []*url.URL
	t.Run("two at once", func(t *testing.T) {
		for range 2 {
			u, err := url.Parse(openPlainRole(t))
			if err != nil {
				t.Fatal(err)
			}
			made = append(made, u)
		}
		for _, u := range made { // the first is still there after the second was made
			storetest.PostgresExec(t, u.String(), "CREATE TABLE mine (id int)")
		}
	})
	if len(made) == 0 {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	db, err := openDB(os.Getenv("CADENZA_TEST_POSTGRES"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, u := range made {
		var left int
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM pg_database WHERE datname = $1) + (SELECT count(*) FROM pg_roles WHERE rolname = $2)`,
			u.Path[1:], u.User.Username()).Scan(&left); err != nil || left != 0 {
			t.Fatalf("%s: %d left behind (%v)", u.Path[1:], left, err)
		}
	}
}

// Every migration, from an empty database and from a v0.1 one with data,
// runs as a role that only owns its database: none may need a superuser.
func TestMigratesAsARoleThatIsNotASuperuser(t *testing.T) {
	dsn := openPlainRole(t)
	db, err := openDB(dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var super bool
	if err := db.QueryRow(`SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil || super {
		t.Fatalf("the test's role is a superuser (%v): it proves nothing", err)
	}
	open := func(t *testing.T) storetest.Store {
		s, err := Open(context.Background(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	t.Run("from v0.1 with data", func(t *testing.T) {
		storetest.Upgrade(t, db, "postgres", open)
		var foreign int
		if err := db.QueryRow(`SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tableowner <> current_user`).Scan(&foreign); err != nil || foreign != 0 {
			t.Fatalf("%d tables are not the role's (%v)", foreign, err)
		}
	})
	t.Run("from nothing", func(t *testing.T) {
		if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
			t.Fatal(err)
		}
		open(t)
	})
}
