package harness

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"sync"
)

// writeTurns is what a test does around the writes of one call: first runs
// right before the first of them, holding no lock of the database, and commit
// right before each commit of a transaction that stores something.
type writeTurns struct {
	mu     sync.Mutex
	first  func()
	commit func(tables []string)
}

func (w *writeTurns) set(first func(), commit func([]string)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.first, w.commit = first, commit
}

func (w *writeTurns) begin() {
	w.mu.Lock()
	first := w.first
	w.first = nil
	w.mu.Unlock()
	if first != nil {
		first()
	}
}

func (w *writeTurns) commits(tables []string) {
	w.mu.Lock()
	commit := w.commit
	w.mu.Unlock()
	if commit != nil && len(tables) > 0 {
		commit(tables)
	}
}

var writesTo = regexp.MustCompile(`(?i)\b(?:INSERT\s+INTO|DELETE\s+FROM|UPDATE)\s+(\w+)`)

var setsToItself = regexp.MustCompile(`(?i)\bUPDATE\s+\w+\s+SET\s+(\w+)\s*=\s*(\w+)\s+WHERE\b`)

// written are the tables a statement stores in. The rows of request_locks are
// locks and no data, and an update that keeps the value locks a row.
func written(query string) []string {
	if m := setsToItself.FindStringSubmatch(query); m != nil && m[1] == m[2] {
		return nil
	}
	var tables []string
	for _, m := range writesTo.FindAllStringSubmatch(query, -1) {
		if t := strings.ToLower(m[1]); t != "request_locks" && t != "set" {
			tables = append(tables, t)
		}
	}
	return tables
}

// wrap returns d with these turns (a sqlstore.DriverWrapper).
func (w *writeTurns) wrap(d driver.Driver) driver.Driver { return turnsDriver{d, w} }

type turnsDriver struct {
	driver.Driver
	turns *writeTurns
}

func (d turnsDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return &turnsConn{Conn: conn, turns: d.turns}, nil
}

// fullConn is what both databases' connections can do.
type fullConn interface {
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
}

type turnsConn struct {
	driver.Conn
	turns  *writeTurns
	inTx   bool
	tables []string // what the open transaction stores in
}

func (c *turnsConn) full() fullConn { return c.Conn.(fullConn) }

func (c *turnsConn) sees(query string) {
	tables := written(query)
	if len(tables) == 0 {
		return
	}
	if c.inTx {
		c.tables = append(c.tables, tables...)
		return
	}
	c.turns.begin()
}

func (c *turnsConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if opts.ReadOnly {
		return c.full().BeginTx(ctx, opts)
	}
	c.turns.begin()
	tx, err := c.full().BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	c.inTx, c.tables = true, nil
	return turnsTx{tx, c}, nil
}

func (c *turnsConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	c.sees(query)
	return c.full().PrepareContext(ctx, query)
}

func (c *turnsConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.sees(query)
	return c.full().ExecContext(ctx, query, args)
}

func (c *turnsConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.sees(query)
	return c.full().QueryContext(ctx, query, args)
}

func (c *turnsConn) CheckNamedValue(v *driver.NamedValue) error {
	if ch, ok := c.Conn.(driver.NamedValueChecker); ok {
		return ch.CheckNamedValue(v)
	}
	return driver.ErrSkip
}

func (c *turnsConn) ResetSession(ctx context.Context) error {
	if r, ok := c.Conn.(driver.SessionResetter); ok {
		return r.ResetSession(ctx)
	}
	return nil
}

func (c *turnsConn) IsValid() bool {
	v, ok := c.Conn.(driver.Validator)
	return !ok || v.IsValid()
}

func (c *turnsConn) Ping(ctx context.Context) error {
	p, ok := c.Conn.(driver.Pinger)
	if !ok {
		return errors.New("the connection has no ping")
	}
	return p.Ping(ctx)
}

type turnsTx struct {
	driver.Tx
	c *turnsConn
}

func (t turnsTx) Commit() error {
	t.c.turns.commits(t.c.tables)
	t.c.inTx = false
	return t.Tx.Commit()
}

func (t turnsTx) Rollback() error {
	t.c.inTx = false
	return t.Tx.Rollback()
}
