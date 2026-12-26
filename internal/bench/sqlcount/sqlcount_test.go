package sqlcount

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	_ "modernc.org/sqlite" // the real driver under test
)

func openCounted(t *testing.T, c *Counter) *sql.DB {
	t.Helper()
	db, err := sqlstore.OpenDB("sqlite", "file:counted?mode=memory&cache=shared", c.Wrap)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestCountsEveryStatementKind(t *testing.T) {
	c := New(time.Hour)
	db := openCounted(t, c)
	ctx := context.Background()
	mustExec(t, db, `CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)`)
	mustExec(t, db, `INSERT INTO t (v) VALUES (?), (?)`, "a", "b")
	rows, err := db.QueryContext(ctx, `SELECT v FROM t ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	rows.Close()
	st, err := db.PrepareContext(ctx, `SELECT COUNT(*) FROM t WHERE v = ?`)
	if err != nil {
		t.Fatal(err)
	}
	var cnt int
	for _, v := range []string{"a", "b", "c"} {
		if err := st.QueryRowContext(ctx, v).Scan(&cnt); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	tx, _ := db.BeginTx(ctx, nil)
	if _, err := tx.ExecContext(ctx, `UPDATE t SET v = 'z'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// create, insert, select, 3 prepared, update.
	if n != 2 || c.Statements() != 7 {
		t.Fatalf("rows %d, statements %d", n, c.Statements())
	}
}

func TestTracksOpenConnections(t *testing.T) {
	c := New(time.Hour)
	db := openCounted(t, c)
	db.SetMaxIdleConns(0)
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.OpenConns() != 1 {
		t.Fatalf("open %d", c.OpenConns())
	}
	conn.Close() // with no idle slots the driver connection closes too
	if c.OpenConns() != 0 {
		t.Fatalf("after close %d", c.OpenConns())
	}
}

func TestSlowLogKeepsSlowestFirst(t *testing.T) {
	c := New(5 * time.Millisecond)
	c.observe(nil, "SELECT   fast", time.Millisecond)
	c.observe(nil, "SELECT slow\n  FROM a", 8*time.Millisecond)
	c.observe(nil, "SELECT slow FROM a", 20*time.Millisecond)
	c.observe(nil, "SELECT slower", 30*time.Millisecond)
	got := c.Slow(10)
	if len(got) != 2 || got[0].SQL != "SELECT slower" || got[1].SQL != "SELECT slow FROM a" || got[1].Count != 2 || got[1].MaxMs != 20 {
		t.Fatalf("slow log %+v", got)
	}
	if len(c.Slow(1)) != 1 {
		t.Fatal("limit ignored")
	}
	if c.Statements() != 4 {
		t.Fatalf("statements %d", c.Statements())
	}
	c.ResetSlow()
	if len(c.Slow(10)) != 0 {
		t.Fatal("reset kept entries")
	}
}

func TestNormalizeShortensLongStatements(t *testing.T) {
	long := "SELECT " + strings.Repeat("x, ", 100)
	if got := normalize(long); len(got) > maxSQL+len("…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("normalized %q", got)
	}
}

func TestQueryTimesUntilRowsClose(t *testing.T) {
	c := New(0) // everything is slow
	db := openCounted(t, c)
	rows, err := db.Query(`SELECT 1`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Statements() != 0 {
		t.Fatal("counted before the rows were read")
	}
	rows.Close()
	if c.Statements() != 1 || len(c.Slow(5)) != 1 {
		t.Fatalf("statements %d slow %v", c.Statements(), c.Slow(5))
	}
}

// A driver with none of the optional interfaces: database/sql must fall back
// to Prepare, and the wrapper must still count each statement once.
type bareDriver struct{}
type bareConn struct{}
type bareStmt struct{}
type bareTx struct{}
type bareRows struct{ done bool }
type bareResult struct{}

func (bareDriver) Open(string) (driver.Conn, error)         { return bareConn{}, nil }
func (bareConn) Prepare(string) (driver.Stmt, error)        { return bareStmt{}, nil }
func (bareConn) Close() error                               { return nil }
func (bareConn) Begin() (driver.Tx, error)                  { return bareTx{}, nil }
func (bareTx) Commit() error                                { return nil }
func (bareTx) Rollback() error                              { return nil }
func (bareStmt) Close() error                               { return nil }
func (bareStmt) NumInput() int                              { return -1 }
func (bareStmt) Exec([]driver.Value) (driver.Result, error) { return bareResult{}, nil }
func (bareStmt) Query([]driver.Value) (driver.Rows, error)  { return &bareRows{}, nil }
func (bareResult) LastInsertId() (int64, error)             { return 0, nil }
func (bareResult) RowsAffected() (int64, error)             { return 1, nil }
func (*bareRows) Columns() []string                         { return []string{"x"} }
func (*bareRows) Close() error                              { return nil }
func (r *bareRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = int64(1)
	return nil
}

func TestFallbacksForMinimalDrivers(t *testing.T) {
	c := New(time.Hour)
	db := sql.OpenDB(connector{c.Wrap(bareDriver{})})
	defer db.Close()
	if _, err := db.Exec(`anything`, 1); err != nil {
		t.Fatal(err)
	}
	var x int
	if err := db.QueryRow(`anything`).Scan(&x); err != nil || x != 1 {
		t.Fatal(err, x)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	if c.Statements() != 2 {
		t.Fatalf("statements %d", c.Statements())
	}
}

type connector struct{ d driver.Driver }

func (c connector) Connect(context.Context) (driver.Conn, error) { return c.d.Open("") }
func (c connector) Driver() driver.Driver                        { return c.d }

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func TestTraceListsTheStatementsBetweenStartAndEnd(t *testing.T) {
	c := New(time.Hour)
	db := openCounted(t, c)
	mustExec(t, db, `CREATE TABLE tr (id INTEGER PRIMARY KEY, v TEXT)`)
	c.StartTrace()
	mustExec(t, db, `INSERT INTO tr (v) VALUES (?)`, "a")
	mustExec(t, db, "INSERT INTO tr (v)\n  VALUES (?)", "b")
	got := c.EndTrace()
	mustExec(t, db, `DELETE FROM tr`)
	if len(got) != 1 || got[0].SQL != "INSERT INTO tr (v) VALUES (?)" || got[0].Count != 2 {
		t.Fatalf("trace %+v", got)
	}
	if again := c.EndTrace(); len(again) != 0 {
		t.Fatalf("a statement after the end was traced: %+v", again)
	}
}

func TestTraceComparesArgumentsAcrossPreparedAndDirectCalls(t *testing.T) {
	db := openCounted(t, New(time.Hour))
	var log []Execution
	call := &Call{Trace: func(e Execution) { log = append(log, e) }}
	ctx := WithCall(t.Context(), call)
	const query = `SELECT ?`
	stmt, err := db.PrepareContext(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	var got string
	if err := db.QueryRowContext(ctx, query, "a").Scan(&got); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"b", "a"} {
		if err := stmt.QueryRowContext(ctx, v).Scan(&got); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, db, `CREATE TABLE items (v TEXT)`)
	if _, err := db.ExecContext(ctx, `DELETE FROM items`); err != nil {
		t.Fatal(err)
	}
	if len(log) != 4 || log[0].Repeated || log[1].Repeated || !log[2].Repeated || !log[3].NoRowsAffected {
		t.Fatalf("trace: %+v", log)
	}
}
