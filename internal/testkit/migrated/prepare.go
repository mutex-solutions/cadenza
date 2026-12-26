package migrated

import (
	"context"
	"database/sql/driver"
	"errors"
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

// One in-memory database lives for one test. Keep its compiled SQL, never its
// results. database/sql serializes access to the driver connection.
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
