package migrated_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

type countingDriver struct {
	driver.Driver
	prepares *int
}

type sqliteConnection interface {
	driver.Conn
	driver.ConnPrepareContext
	driver.ConnBeginTx
	driver.Pinger
	driver.Validator
	driver.SessionResetter
	Deserialize([]byte) error
}

type countingConn struct {
	sqliteConnection
	prepares *int
}

func (d countingDriver) Open(dsn string) (driver.Conn, error) {
	c, err := d.Driver.Open(dsn)
	if err != nil {
		return nil, err
	}
	return countingConn{c.(sqliteConnection), d.prepares}, nil
}

func (c countingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	*c.prepares++
	return c.sqliteConnection.PrepareContext(ctx, query)
}

// What another connection wrote is read, and an idle statement holds nothing
// that keeps the file's log from being emptied.
func TestAFilesQueriesPrepareOnceToo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	migrated.File(t, path)
	prepared := 0
	open := func(wrap sqlstore.DriverWrapper) *sql.DB {
		db, err := sqlstore.OpenDB("sqlite", "file:"+path+"?_pragma=journal_mode(wal)", wrap)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		db.SetMaxOpenConns(1)
		return db
	}
	other := open(nil)
	if _, err := other.ExecContext(t.Context(), `CREATE TABLE n (v)`); err != nil {
		t.Fatal(err)
	}
	db := open(func(d driver.Driver) driver.Driver { return migrated.Prepared(countingDriver{d, &prepared}) })
	for i := range 3 {
		if _, err := other.ExecContext(t.Context(), `INSERT INTO n VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		var got, busy, log, moved int
		if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM n`).Scan(&got); err != nil || got != i+1 {
			t.Fatalf("read %d rows, %v; want %d", got, err, i+1)
		}
		if err := other.QueryRowContext(t.Context(), `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &log, &moved); err != nil || busy != 0 {
			t.Fatalf("the log is still held: %d, %v", busy, err)
		}
	}
	if prepared != 1 {
		t.Errorf("prepared the same query %d times, want 1", prepared)
	}
}

func TestRepeatedQueriesPrepareOnceButReadFreshRows(t *testing.T) {
	prepared := 0
	db := memory(t, func(d driver.Driver) driver.Driver {
		return migrated.Driver(countingDriver{d, &prepared})
	})
	for i := range 3 {
		var got int
		if err := db.QueryRowContext(t.Context(), `SELECT ?`, i).Scan(&got); err != nil || got != i {
			t.Fatalf("read %d, %v; want %d", got, err, i)
		}
	}
	if prepared != 1 {
		t.Errorf("prepared the same query %d times, want 1", prepared)
	}
}
