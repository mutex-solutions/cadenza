package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// The database is the same after a restart; another database, or a settings
// table that was loaded again, is another one. The name holds no password.
func TestPlaceTellsACopy(t *testing.T) {
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	placeOf := func(url string) string {
		t.Helper()
		s, err := Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		p, err := s.Place(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	u := storetest.PostgresDB(t, admin, "")
	url := u.String()
	first := placeOf(url)
	if again := placeOf(url); again != first {
		t.Errorf("after a restart %q, before %q", again, first)
	}
	if pw, _ := u.User.Password(); pw != "" && strings.Contains(first, ":"+pw+"@") {
		t.Error("the name holds the password")
	}
	if !strings.HasPrefix(first, u.Hostname()) {
		t.Errorf("%q does not name the server", first)
	}
	if p := placeOf(storetest.PostgresDB(t, admin, "").String()); p == first {
		t.Errorf("another database has the same name %q", p)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `CREATE TABLE loaded (LIKE settings INCLUDING ALL); DROP TABLE settings; ALTER TABLE loaded RENAME TO settings`); err != nil {
		t.Fatal(err)
	}
	if p := placeOf(url); p == first {
		t.Errorf("a table that was loaded again has the same name %q", p)
	}
}
