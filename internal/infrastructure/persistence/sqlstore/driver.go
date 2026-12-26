package sqlstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
)

// DriverWrapper wraps a database driver, for example to count queries in the
// benchmarks (internal/bench) or to record request metrics and spans.
type DriverWrapper func(driver.Driver) driver.Driver

// OpenDB opens the registered driver name with dsn, through wrap when it is
// set. It does not connect; call PingContext for that.
func OpenDB(name, dsn string, wrap DriverWrapper) (*sql.DB, error) {
	db, err := sql.Open(name, dsn)
	if err != nil || wrap == nil {
		return db, err
	}
	drv := db.Driver()
	if err := db.Close(); err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	return sql.OpenDB(dsnConnector{dsn: dsn, drv: wrap(drv)}), nil
}

// dsnConnector opens every connection with the same DSN through drv.
type dsnConnector struct {
	dsn string
	drv driver.Driver
}

func (c dsnConnector) Connect(context.Context) (driver.Conn, error) { return c.drv.Open(c.dsn) }

func (c dsnConnector) Driver() driver.Driver { return c.drv }
