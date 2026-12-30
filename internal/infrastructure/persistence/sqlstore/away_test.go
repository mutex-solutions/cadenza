package sqlstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type pgErr string

func (e pgErr) Error() string    { return "SQLSTATE " + string(e) }
func (e pgErr) SQLState() string { return string(e) }

type liteErr int

func (e liteErr) Error() string { return fmt.Sprintf("sqlite (%d)", int(e)) }
func (e liteErr) Code() int     { return int(e) }

type unsentErr struct{ error }

func (unsentErr) SafeToRetry() bool { return true }

// A database that is away for now is told apart from a wrong statement.
func TestFaultTellsADatabaseThatIsAway(t *testing.T) {
	broken := &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")}
	for _, tt := range []struct {
		name string
		err  error
		away bool
	}{
		{"starting", pgErr("57P03"), true},
		{"stopping", pgErr("57P01"), true},
		{"crashed", pgErr("57P02"), true},
		{"read-only", pgErr("25006"), true},
		{"out of connections", pgErr("53300"), true},
		{"disk full", pgErr("53100"), true},
		{"I/O error", pgErr("58030"), true},
		{"connection failure", pgErr("08006"), true},
		{"broken connection", broken, true},
		{"half an answer", io.ErrUnexpectedEOF, true},
		{"dropped connection", driver.ErrBadConn, true},
		{"nothing sent", unsentErr{errors.New("conn closed")}, true},
		{"closed connection", pgconn.ErrConnClosed, true},
		{"no connection left in a pooler", &pgconn.PgError{Severity: "FATAL", Code: "08P01"}, true},
		{"no connection", AwayConnect(errors.New("dial: refused")), true},
		{"no connection in time", AwayConnect(context.DeadlineExceeded), true},
		{"SQLite full", liteErr(13), true},
		{"SQLite I/O error", liteErr(4874), true},

		{"wrong password", AwayConnect(pgErr("28P01")), false},
		{"no such database", AwayConnect(pgErr("3D000")), false},
		{"syntax error", pgErr("42601"), false},
		{"unique", pgErr("23505"), false},
		{"wrong parameters", pgErr("08P01"), false},
		{"statement too large", pgErr("53400"), false},
		{"statement took too long", pgErr("57014"), false},
		{"SQLite busy", liteErr(5), false},
		{"SQLite constraint", liteErr(2067), false},
		{"SQLite wrong statement", liteErr(1), false},
		{"the caller left", AwayConnect(context.Canceled), false},
		{"the caller's time ended", context.DeadlineExceeded, false},
		{"any other", errors.New("sql: Scan error"), false},
	} {
		got := Fault(fmt.Errorf("query: %w", tt.err), "read artifact")
		if kernel.DatabaseAway(got) != tt.away || (got.Kind == kernel.KindUnavailable) != tt.away || (got.Kind == kernel.KindInternal) == tt.away {
			t.Errorf("%s: kind %s, reason %q", tt.name, got.Kind, got.Reason)
		}
		if !errors.Is(got, tt.err) || !strings.Contains(got.Error(), "read artifact") {
			t.Errorf("%s: the log misses the cause: %v", tt.name, got)
		}
	}
}

// Only a write whose answer got lost may have been stored.
func TestLostWriteOnlyWhenNobodyKnows(t *testing.T) {
	for _, tt := range []struct {
		err    error
		unsure bool
	}{
		{&net.OpError{Op: "read", Err: errors.New("reset")}, true},
		{io.ErrUnexpectedEOF, true},
		{pgErr("57P01"), true},
		{pgErr("08006"), true},
		{pgconn.ErrConnClosed, true},
		{liteErr(10), true},

		{pgErr("25006"), false},
		{pgErr("53100"), false},
		{pgErr("53300"), false},
		{pgErr("57P03"), false},
		{liteErr(13), false},
		{driver.ErrBadConn, false},
		{unsentErr{errors.New("conn closed")}, false},
		{AwayConnect(errors.New("refused")), false},
		{pgErr("23505"), false},
	} {
		got := Fault(LostWrite(tt.err), "commit")
		if (got.Reason == kernel.ReasonDatabaseAwayUnsure) != tt.unsure {
			t.Errorf("%v: reason %q", tt.err, got.Reason)
		}
	}
	if err := LostWrite(nil); err != nil {
		t.Errorf("a write that worked: %v", err)
	}
}

// A write refused because the lock's connection broke is over once the
// database is back.
func TestWriterLostIsUnavailable(t *testing.T) {
	if err := WriterLostError(); !kernel.HasReason(err, kernel.ReasonDatabaseAway) || !strings.Contains(err.Error(), "writer lock") {
		t.Fatalf("got %v", err)
	}
}

// lostAnswers is a database that takes every query and is gone before it answers.
type lostAnswers struct{}

func (l lostAnswers) Connect(context.Context) (driver.Conn, error) { return l, nil }
func (lostAnswers) Driver() driver.Driver                          { return nil }
func (lostAnswers) Prepare(string) (driver.Stmt, error)            { return nil, io.ErrUnexpectedEOF }
func (lostAnswers) Begin() (driver.Tx, error)                      { return nil, io.ErrUnexpectedEOF }
func (lostAnswers) Close() error                                   { return nil }
func (lostAnswers) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return nil, io.ErrUnexpectedEOF
}

// A query that starts with WITH is unsure only when it stores something.
func TestAReadWithAnswersLostStoredNothing(t *testing.T) {
	d := sql.OpenDB(lostAnswers{})
	defer d.Close()
	for query, unsure := range map[string]bool{
		"SELECT 1": false,
		"WITH page AS (SELECT updated_at FROM threads) SELECT * FROM page":       false,
		"-- name: Page :many\nWITH page(id) AS (VALUES (1)) SELECT id FROM page": false,
		"insert into t values (1) returning id":                                  true,
		"WITH gone AS (DELETE FROM t RETURNING id) SELECT id FROM gone":          true,
	} {
		rows, err := SharedPool(d).QueryContext(context.Background(), query)
		if err == nil {
			t.Fatal(rows.Err(), rows.Close())
		}
		if got := Fault(err, "query"); (got.Reason == kernel.ReasonDatabaseAwayUnsure) != unsure {
			t.Errorf("%s: %v", query, got)
		}
	}
}

type interruptedRead struct {
	lostAnswers
	table   string
	reached bool
}

func (d *interruptedRead) Connect(context.Context) (driver.Conn, error) { return d, nil }
func (d *interruptedRead) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return d, nil
}
func (*interruptedRead) Commit() error   { return nil }
func (*interruptedRead) Rollback() error { return nil }
func (d *interruptedRead) QueryContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(q, "FROM "+d.table+" ") {
		d.reached = true
		return nil, io.ErrUnexpectedEOF
	}
	return &restoreRows{column: strings.Contains(q, "pragma_table_info") || strings.Contains(q, "information_schema.columns")}, nil
}

type restoreRows struct{ column bool }

func (*restoreRows) Columns() []string { return []string{"name", "type"} }
func (*restoreRows) Close() error      { return nil }
func (r *restoreRows) Next(dst []driver.Value) error {
	if !r.column {
		return io.EOF
	}
	r.column = false
	dst[0], dst[1] = "id", "text"
	return nil
}
func TestRestoreReadWhileAway(t *testing.T) {
	for _, dialect := range []Dialect{SQLite, Postgres} {
		for _, table := range []string{"key_helpers", "copy_recipients"} {
			d := &interruptedRead{table: table}
			db := sql.OpenDB(d)
			_, err := ReadOpen(t.Context(), db, dialect, nil)
			db.Close()
			if !d.reached || !kernel.HasReason(err, kernel.ReasonDatabaseAway) {
				t.Errorf("%d %s: reached %t, want database away, got %v", dialect, table, d.reached, err)
			}
		}
	}
}
