package postgres

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// planned notes how every query runs, and then runs it again for its rows.
type planned struct {
	*sql.Conn
	plan string
}

func (p *planned) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := p.Conn.QueryContext(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		p.plan += line + "\n"
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return p.Conn.QueryContext(ctx, query, args...)
}

// Several processes reading together need shared memory, of which a container
// has 64 MB unless told otherwise: a few people who look at their usage at once
// would use it up. So one process adds up the files, however many there are.
func TestFilesAreAddedUpInOneProcess(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	conn, err := openForTest(t, url).p.Read.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, query := range []string{
		`INSERT INTO files (owner_id, sha256, size, type, name, created_at) SELECT 'o_1', lpad(to_hex(n), 64, '0'), 10, '', '', 1 FROM generate_series(1, 2000) n`,
		`INSERT INTO artifact_files (owner_id, sha256, thread_id) SELECT 'o_1', lpad(to_hex(n), 64, '0'), 't_1' FROM generate_series(1, 1000) n`,
		`ANALYZE files`, `ANALYZE artifact_files`,
		// Postgres now takes more processes wherever it may.
		`SET parallel_setup_cost = 0`, `SET parallel_tuple_cost = 0`, `SET min_parallel_table_scan_size = 0`, `SET min_parallel_index_scan_size = 0`,
	} {
		if _, err := conn.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	control := &planned{Conn: conn}
	rows, err := control.QueryContext(t.Context(), `SELECT SUM(size) FROM files`)
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if !strings.Contains(control.plan, "Gather") {
		t.Fatalf("this server takes one process for everything:\n%s", control.plan)
	}
	for _, owner := range []string{"o_1", ""} {
		q := &planned{Conn: conn}
		sums, err := sqlstore.FileBytes(t.Context(), q, dialect, owner)
		if err != nil {
			t.Fatal(err)
		}
		if got := sums["o_1"]; got.Needed != 10_000 || got.Kept != 10_000 {
			t.Errorf("account %q: %+v", owner, got)
		}
		if q.plan == "" || strings.Contains(q.plan, "Gather") {
			t.Errorf("account %q: more than one process:\n%s", owner, q.plan)
		}
	}
}

// What doesn't fit in memory goes through temporary files, which wait for a
// busy disk. The files of an account are matched in memory, also when the
// server allows each query little of it, and the connection keeps its setting.
func TestFilesAreAddedUpWithoutTemporaryFiles(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	conn, err := openForTest(t, url).p.Read.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, query := range []string{
		`INSERT INTO files (owner_id, sha256, size, type, name, created_at) SELECT 'o_1', lpad(to_hex(n), 64, '0'), 10, '', '', 1 FROM generate_series(1, 20000) n`,
		`INSERT INTO artifact_files (owner_id, sha256, thread_id) SELECT 'o_1', lpad(to_hex(n), 64, '0'), 't_1' FROM generate_series(1, 15000) n`,
		`ANALYZE files`, `ANALYZE artifact_files`,
	} {
		if _, err := conn.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	for _, setting := range []string{"256kB", "32MB"} {
		if _, err := conn.ExecContext(t.Context(), `SET work_mem = '`+setting+`'`); err != nil {
			t.Fatal(err)
		}
		for _, owner := range []string{"o_1", ""} {
			q := &planned{Conn: conn}
			sums, err := sqlstore.FileBytes(t.Context(), q, dialect, owner)
			if err != nil {
				t.Fatal(err)
			}
			if got := sums["o_1"]; got.Needed != 150_000 || got.Kept != 50_000 {
				t.Errorf("account %q: %+v", owner, got)
			}
			if q.plan == "" || strings.Contains(q.plan, "temp ") {
				t.Errorf("account %q with %s: temporary files:\n%s", owner, setting, q.plan)
			}
		}
		var now string
		if err := conn.QueryRowContext(t.Context(), `SHOW work_mem`).Scan(&now); err != nil || now != setting {
			t.Errorf("afterwards the connection has %s, %v; want %s", now, err, setting)
		}
	}
}
