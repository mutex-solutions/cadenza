package migrated

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
)

// Let database/sql use PrepareContext for both queries and writes rather than
// SQLite's one-shot QueryContext and ExecContext. Keep the other connection hooks.
type sqliteConn interface {
	driver.Conn
	driver.ConnPrepareContext
	driver.ConnBeginTx
	driver.Pinger
	driver.Validator
	driver.SessionResetter
}

type sqliteStmt interface {
	driver.Stmt
	driver.StmtExecContext
	driver.StmtQueryContext
}

// Prepared wraps a driver (a sqlstore.DriverWrapper) for a test that runs the
// same few statements thousands of times on a database file: SQLite compiles
// each once for a connection. Every statement still runs, and a counter
// around it counts each. Other databases' connections are left alone.
func Prepared(d driver.Driver) driver.Driver { return preparing{d} }

type preparing struct{ driver.Driver }

func (p preparing) Open(dsn string) (driver.Conn, error) {
	conn, err := p.Driver.Open(dsn)
	if c, ok := conn.(sqliteConn); ok && err == nil && strings.HasPrefix(dsn, "file:") {
		return &preparedConn{c, make(map[string]*statement)}, nil
	}
	return conn, err
}

// One database lives for one test. Keep its compiled SQL, never its results.
// database/sql serializes access to the driver connection.
type preparedConn struct {
	sqliteConn
	idle map[string]*statement
}

func (c *preparedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if s := c.idle[query]; s != nil {
		delete(c.idle, query)
		return s, nil
	}
	s, err := c.sqliteConn.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &statement{s.(sqliteStmt), c, query}, nil
}

func (c *preparedConn) Close() error {
	var err error
	for _, s := range c.idle {
		err = errors.Join(err, s.sqliteStmt.Close())
	}
	return errors.Join(err, c.sqliteConn.Close())
}

type statement struct {
	sqliteStmt
	conn  *preparedConn
	query string
}

// A second use while rows are open gets a separate statement. Keep just one.
func (s *statement) Close() error {
	if s.conn.idle[s.query] != nil {
		return s.sqliteStmt.Close()
	}
	s.conn.idle[s.query] = s
	return nil
}
