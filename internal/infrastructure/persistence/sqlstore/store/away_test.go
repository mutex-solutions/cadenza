package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"reflect"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// away is a database that takes no connection.
type away struct{ asked *atomic.Int64 }

func (a away) Connect(context.Context) (driver.Conn, error) {
	a.asked.Add(1)
	return nil, sqlstore.AwayConnect(errors.New("connection refused"))
}
func (away) Driver() driver.Driver { return nil }

// views are the store's own, by name.
func views(s *Store) map[string]reflect.Value {
	out := map[string]reflect.Value{}
	for name, view := range map[string]any{
		"access": s.Access(), "account": s.Account(), "archive": s.Archive(), "library": s.Library(), "permission": s.Permission(),
		"files": s.Files(), "catalog": s.Catalog(), "notify": s.Notify(), "events": s.Events(), "settings": s.Settings(),
		"legal": s.Legal(), "sharing": s.Sharing(), "keys": s.Keys(),
	} {
		out[name] = reflect.ValueOf(view)
	}
	return out
}

// Whatever is asked of a database that is away, the error says so: none reads
// like a fault of the server.
func TestEveryCallSaysThatTheDatabaseIsAway(t *testing.T) {
	var asked atomic.Int64
	d := sql.OpenDB(away{&asked})
	defer d.Close()
	s := New(sqlstore.SharedPool(d), Engine{Dialect: sqlstore.Postgres})
	seen := 0
	for name, v := range views(s) {
		for i := range v.NumMethod() {
			before := asked.Load()
			err, called := callEmpty(v.Method(i))
			if !called || asked.Load() == before {
				continue // nothing to ask the database for
			}
			seen++
			if !kernel.DatabaseAway(err) {
				t.Errorf("%s.%s: %v", name, v.Type().Method(i).Name, err)
			}
		}
	}
	if seen < 300 {
		t.Errorf("only %d calls reached the database", seen)
	}
}

// cutLine is a database that takes every statement and is gone before it
// answers one. A statement counts as a write unless a transaction, which then
// is never stored, holds it.
type cutLine struct{ wrote, read *atomic.Int64 }

func (l cutLine) Connect(context.Context) (driver.Conn, error) { return &cutConn{cutLine: l}, nil }
func (cutLine) Driver() driver.Driver                          { return nil }

type cutConn struct {
	cutLine
	inTx bool
}

var (
	errCut = &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")}
	writes = regexp.MustCompile(`(?m)^\s*(INSERT|UPDATE|DELETE)\b`)
)

func (c *cutConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not prepared here") }
func (c *cutConn) Close() error                        { return nil }
func (c *cutConn) Begin() (driver.Tx, error)           { c.inTx = true; return c, nil }
func (c *cutConn) Commit() error                       { c.inTx = false; return nil }
func (c *cutConn) Rollback() error                     { c.inTx = false; return nil }
func (c *cutConn) CheckNamedValue(*driver.NamedValue) error {
	return nil
}

func (c *cutConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if !c.inTx && writes.MatchString(query) {
		c.wrote.Add(1)
	} else {
		c.read.Add(1)
	}
	return cutRows{}, nil
}

func (c *cutConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	_, _ = c.QueryContext(ctx, query, args)
	return nil, errCut
}

// cutRows tells of the cut only when a row is asked for, as a driver does.
type cutRows struct{}

func (cutRows) Columns() []string         { return nil }
func (cutRows) Close() error              { return nil }
func (cutRows) Next([]driver.Value) error { return errCut }

// Whatever stores something in a statement of its own says that it may have
// been stored when the answer got lost, also when that shows only as its rows
// are read. A read, and all in a transaction, says to try again.
func TestAWriteWithoutAnAnswerIsUnsure(t *testing.T) {
	for _, dialect := range []sqlstore.Dialect{sqlstore.SQLite, sqlstore.Postgres} {
		var l cutLine
		l.wrote, l.read = new(atomic.Int64), new(atomic.Int64)
		d := sql.OpenDB(l)
		defer d.Close()
		s := New(sqlstore.SharedPool(d), Engine{Dialect: dialect})
		single, reads := 0, 0
		for name, v := range views(s) {
			for i := range v.NumMethod() {
				l.wrote.Store(0)
				l.read.Store(0)
				err, called := callEmpty(v.Method(i))
				if !called || l.wrote.Load()+l.read.Load() == 0 {
					continue
				}
				want := kernel.ReasonDatabaseAway
				if l.wrote.Load() > 0 {
					want = kernel.ReasonDatabaseAwayUnsure
					single++
				} else {
					reads++
				}
				if !kernel.HasReason(err, want) {
					t.Errorf("dialect %d: %s.%s: want %s, got %v", dialect, name, v.Type().Method(i).Name, want, err)
				}
			}
		}
		if single < 100 || reads < 100 {
			t.Errorf("dialect %d: only %d writes and %d reads reached the database", dialect, single, reads)
		}
	}
}

// callEmpty calls m with a context and empty values, and returns its error;
// called is false when m needs more than that.
func callEmpty(m reflect.Value) (err error, called bool) { //nolint:revive // the error is the value under test
	defer func() {
		if recover() != nil {
			err, called = nil, false
		}
	}()
	in := make([]reflect.Value, 0, m.Type().NumIn())
	for i := range m.Type().NumIn() {
		in = append(in, emptyArg(m.Type().In(i)))
	}
	call := m.Call
	if m.Type().IsVariadic() {
		call = m.CallSlice
	}
	for _, out := range call(in) {
		if e, ok := out.Interface().(error); ok {
			return e, true
		}
	}
	return nil, true
}

func emptyArg(t reflect.Type) reflect.Value {
	switch {
	case t == reflect.TypeFor[context.Context]():
		return reflect.ValueOf(context.Background())
	case t.Kind() == reflect.Pointer:
		return reflect.New(t.Elem())
	case t.Kind() == reflect.Slice:
		return reflect.MakeSlice(t, 1, 1)
	case t.Kind() == reflect.Func:
		return reflect.MakeFunc(t, func([]reflect.Value) []reflect.Value {
			out := make([]reflect.Value, t.NumOut())
			for i := range out {
				out[i] = reflect.Zero(t.Out(i))
			}
			return out
		})
	}
	return reflect.Zero(t)
}
