package sqlstore

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"
)

// leftWorld is an empty database with the log of n deleted accounts, o_0 on.
func leftWorld(t *testing.T, n int) (*sql.DB, *LeftBehind) {
	t.Helper()
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := Migrate(context.Background(), d, "sqlite"); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		exec(t, d, "sqlite", `INSERT INTO admin_log (id, at, actor, action, target, detail) VALUES ('l`+strconv.Itoa(i)+`', 5, 'a', 'delete', 'o_`+strconv.Itoa(i)+`', '')`)
	}
	return d, NewLeftBehind(SQLite, d, func(ctx context.Context, fn func(Execer) error) error {
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := fn(tx); err != nil {
			return err
		}
		return tx.Commit()
	})
}

// One run deletes up to its limits and the next ones go on, over more lines of
// the log than one looks through, also when several share a moment.
func TestLeftBehindGoesInSmallSteps(t *testing.T) {
	d, l := leftWorld(t, 7)
	l.Limits = LeftBehindLimits{Lines: 2, Rows: 3, Steps: 2}
	for i := range 40 {
		exec(t, d, "sqlite", `INSERT INTO files (owner_id, sha256, size, type, name, created_at) VALUES ('o_5', 'sha`+strconv.Itoa(i)+`', 1, 'x', 'x', 1)`)
	}
	exec(t, d, "sqlite", `INSERT INTO files (owner_id, sha256, size, type, name, created_at) VALUES ('o_there', 'sha1', 1, 'x', 'x', 1)`)
	count := func(q string) (n int) {
		t.Helper()
		if err := d.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	left, runs := 40, 0
	for ; left > 0 && runs < 30; runs++ {
		res, err := l.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		now := count(`SELECT COUNT(*) FROM files WHERE owner_id = 'o_5'`)
		if left-now != res.Files || res.Files > 6 {
			t.Fatalf("run %d deleted %d, says %+v; want 6 at the most", runs, left-now, res)
		}
		left = now
	}
	if left != 0 || runs < 9 {
		t.Errorf("%d rows are left after %d runs", left, runs)
	}
	if n := count(`SELECT COUNT(*) FROM pending_file_deletions`); n != 40 {
		t.Errorf("%d files are marked for the sweep, want 40", n)
	}
	if n := count(`SELECT COUNT(*) FROM files`); n != 1 {
		t.Errorf("%d records of accounts that are there, want 1", n)
	}
}

// Every look into a table is by an index: a big library isn't read whole.
func TestLeftBehindReadsByIndex(t *testing.T) {
	d, l := leftWorld(t, 0)
	tables, err := l.lookIn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) < 40 {
		t.Fatalf("it looks in %d tables only: %v", len(tables), tables)
	}
	for _, table := range tables {
		where := leftThrough[table]
		if where == "" {
			where = "owner_id = ?"
		}
		rows, err := d.Query("EXPLAIN QUERY PLAN SELECT 1 FROM "+table+" WHERE "+where+" LIMIT 5", "o_1") //nolint:gosec // both come from the fixed lists
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, parent, unused int
			var step string
			if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(step, "SCAN") {
				t.Errorf("%s: %s", table, step)
			}
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
