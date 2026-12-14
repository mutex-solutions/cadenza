package sqlcount

import (
	"context"
	"database/sql/driver"
	"errors"
	"time"
)

// Wrap returns d with every connection counted and every statement timed.
// Its signature matches sqlstore.DriverWrapper.
func (c *Counter) Wrap(d driver.Driver) driver.Driver { return &countingDriver{Driver: d, c: c} }

type countingDriver struct {
	driver.Driver
	c *Counter
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	d.c.open.Add(1)
	return &countingConn{Conn: conn, c: d.c}, nil
}

// countingConn passes every optional driver interface through, so
// database/sql behaves as it would with the plain driver.
type countingConn struct {
	driver.Conn
	c *Counter
}

func (c *countingConn) Close() error {
	c.c.open.Add(-1)
	return c.Conn.Close()
}

func (c *countingConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *countingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	var st driver.Stmt
	var err error
	if p, ok := c.Conn.(driver.ConnPrepareContext); ok {
		st, err = p.PrepareContext(ctx, query)
	} else {
		st, err = c.Conn.Prepare(query)
	}
	if err != nil {
		return nil, err
	}
	return &countingStmt{Stmt: st, c: c.c, query: query}, nil
}

func (c *countingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if b, ok := c.Conn.(driver.ConnBeginTx); ok {
		return b.BeginTx(ctx, opts)
	}
	return c.Conn.Begin() //nolint:staticcheck // fallback for drivers without BeginTx
}

func (c *countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	e, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	start := time.Now()
	res, err := e.ExecContext(ctx, query, args)
	if !errors.Is(err, driver.ErrSkip) {
		c.c.observe(query, time.Since(start))
	}
	return res, err
}

func (c *countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	start := time.Now()
	rows, err := q.QueryContext(ctx, query, args)
	if errors.Is(err, driver.ErrSkip) {
		return nil, err
	}
	if err != nil {
		c.c.observe(query, time.Since(start))
		return nil, err
	}
	return &countingRows{Rows: rows, c: c.c, query: query, start: start}, nil
}

func (c *countingConn) Ping(ctx context.Context) error {
	if p, ok := c.Conn.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *countingConn) ResetSession(ctx context.Context) error {
	if r, ok := c.Conn.(driver.SessionResetter); ok {
		return r.ResetSession(ctx)
	}
	return nil
}

func (c *countingConn) IsValid() bool {
	if v, ok := c.Conn.(driver.Validator); ok {
		return v.IsValid()
	}
	return true
}

func (c *countingConn) CheckNamedValue(nv *driver.NamedValue) error {
	if ch, ok := c.Conn.(driver.NamedValueChecker); ok {
		return ch.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

// countingRows times a query until its rows are closed, so reading the
// results counts as part of the statement.
type countingRows struct {
	driver.Rows
	c      *Counter
	query  string
	start  time.Time
	closed bool
}

func (r *countingRows) Close() error {
	if !r.closed {
		r.closed = true
		r.c.observe(r.query, time.Since(r.start))
	}
	return r.Rows.Close()
}
