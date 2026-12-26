package migrated_test

import (
	"context"
	"database/sql/driver"
	"testing"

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
