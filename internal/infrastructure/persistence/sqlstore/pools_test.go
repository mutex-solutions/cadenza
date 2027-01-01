package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	_ "modernc.org/sqlite"
)

func TestAccountBytesUseReadPool(t *testing.T) {
	if files, _ := fileBytesSQL(SQLite, ""); !isRead(TextBytesByAccountSQL(SQLite)) || !isRead(files) {
		t.Fatal("listing account usage must leave the SQLite writer free")
	}
}

func TestIsRead(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{"SELECT 1", true},
		{"  select * FROM t", true},
		{"-- name: GetThread :one\nSELECT * FROM threads", true},
		{"-- a\n-- b\n\tSELECT 1", true},
		{"-- name: AppendEvent :one\nINSERT INTO events (kind) VALUES (?) RETURNING seq", false},
		{"UPDATE t SET a = 1", false},
		{"WITH x AS (SELECT 1) DELETE FROM t", false},
		{"SELECTED", false},
		{"SELECT", false},
		{"-- only a comment", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isRead(tt.query); got != tt.want {
			t.Errorf("isRead(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

func memDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	return d
}

func TestLockWriteLetsOneWriterIn(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	var inside atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				unlock, err := p.LockWrite(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				if n := inside.Add(1); n > 1 {
					t.Errorf("%d writers hold the lock at once", n)
				}
				runtime.Gosched()
				inside.Add(-1)
				unlock()
			}
		}()
	}
	wg.Wait()
}

func TestLockWriteGivesUpWithContext(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	unlock, err := p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.LockWrite(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	unlock()
	u, err := p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	u()
}

func TestPauseHoldsWritersAndReadsUntilResumed(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	resume, err := p.Pause(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.LockWrite(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a writer got in during a pause: %v", err)
	}
	if p.reads.TryRLock() {
		t.Fatal("a read could start during a pause")
	}
	resume()
	unlock, err := p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	var n int
	if err := p.QueryRowContext(context.Background(), `SELECT 1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("read after resume: %d, %v", n, err)
	}
}

// No more reads start at once than the read pool has connections; one that
// cannot start gives up with its context.
func TestReadsStartWithinTheirSlots(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	done, err := p.startRead(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.QueryContext(ctx, `SELECT 1`); !errors.Is(err, context.Canceled) {
		t.Fatalf("a read started without a free slot: %v", err)
	}
	var n int
	if err := p.QueryRowContext(ctx, `SELECT 1`).Scan(&n); !errors.Is(err, context.Canceled) {
		t.Fatalf("a one-row read started without a free slot: %v", err)
	}
	done()
	if err := p.QueryRowContext(context.Background(), `SELECT 1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("read once the slot is free: %d, %v", n, err)
	}
}

// Every way a statement can write waits for the right to write: Exec, a
// query that is not a plain SELECT, and Prepare.
func TestEveryWriteWaitsForTheWriteLock(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	unlock, err := p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	const insert = `INSERT INTO t (v) VALUES (1) RETURNING v`
	if _, err := p.ExecContext(ctx, `CREATE TABLE t (v INTEGER)`); !errors.Is(err, context.Canceled) {
		t.Errorf("exec: %v", err)
	}
	if _, err := p.QueryContext(ctx, insert); !errors.Is(err, context.Canceled) {
		t.Errorf("query: %v", err)
	}
	var v int
	if err := p.QueryRowContext(ctx, insert).Scan(&v); !errors.Is(err, context.Canceled) {
		t.Errorf("query row: %v", err)
	}
	if _, err := p.PrepareContext(ctx, insert); !errors.Is(err, context.Canceled) {
		t.Errorf("prepare: %v", err)
	}
}

// Pause returns only once the reads that were starting have started.
func TestPauseWaitsForStartingReads(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	done, err := p.startRead(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var readStarted atomic.Bool
	paused := make(chan bool)
	go func() {
		resume, err := p.Pause(context.Background())
		if err != nil {
			t.Error(err)
		}
		paused <- readStarted.Load()
		resume()
	}()
	readStarted.Store(true)
	done()
	if !<-paused {
		t.Fatal("Pause returned while a read was still starting")
	}
}

func TestSharedPoolDoesNotSerialize(t *testing.T) {
	p := SharedPool(memDB(t))
	u1, err := p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	u2, err := p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	u1()
	u2()
}

type fakeBackground struct {
	err     error
	stopped bool
}

func (f *fakeBackground) Stop()      { f.stopped = true }
func (f *fakeBackground) Err() error { return f.err }

func TestBackgroundFailsPingAndStopsOnClose(t *testing.T) {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	p := SerialWriter(d, d, 1)
	bg := &fakeBackground{}
	p.Run(bg)
	ctx := context.Background()
	if err := p.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	bg.err = errors.New("disk full")
	if err := p.Ping(ctx); !errors.Is(err, bg.err) {
		t.Fatalf("ping: got %v, want the background error", err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if !bg.stopped {
		t.Fatal("close did not stop the background work")
	}
}

// A server too busy to hand out a connection still hears of failed upkeep.
func TestPingTellsOfFailedUpkeepWithoutAConnection(t *testing.T) {
	d := memDB(t)
	p := SerialWriter(d, d, 1)
	bg := &fakeBackground{err: errors.New("disk I/O error")}
	p.Run(bg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Ping(ctx); !errors.Is(err, bg.err) {
		t.Fatalf("ping: got %v, want the background error", err)
	}
}

// closesAfter records whether the pool was already closed when it closed.
type closesAfter struct {
	pool      *sql.DB
	poolAlive *bool
}

func (c closesAfter) Close() error {
	*c.poolAlive = c.pool.Ping() == nil
	return errors.New("held close")
}

func TestHeldClosesAfterThePools(t *testing.T) {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	p := SerialWriter(d, d, 1)
	alive := true
	p.Hold(closesAfter{pool: d, poolAlive: &alive})
	if err := p.Close(); err == nil || err.Error() != "held close" {
		t.Fatalf("close: got %v, want the held closer's error", err)
	}
	if alive {
		t.Fatal("the held closer closed before the pools")
	}
}

func TestRoutesStatements(t *testing.T) {
	w, r := memDB(t), memDB(t)
	for _, d := range []*sql.DB{w, r} {
		if _, err := d.Exec(`CREATE TABLE t (v INTEGER)`); err != nil {
			t.Fatal(err)
		}
	}
	p := SerialWriter(w, r, 1)
	ctx := context.Background()
	if _, err := p.ExecContext(ctx, `INSERT INTO t (v) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	var v int
	if err := p.QueryRowContext(ctx, `INSERT INTO t (v) VALUES (2) RETURNING v`).Scan(&v); err != nil || v != 2 {
		t.Fatalf("insert returning: %d, %v", v, err)
	}
	count := func(d *sql.DB) (n int) {
		if err := d.QueryRow(`SELECT COUNT(*) FROM t`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(w) != 2 || count(r) != 0 {
		t.Fatalf("writes went to the wrong pool: writer %d rows, reader %d", count(w), count(r))
	}
	if _, err := r.Exec(`INSERT INTO t (v) VALUES (7)`); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRowContext(ctx, `SELECT v FROM t`).Scan(&v); err != nil || v != 7 {
		t.Fatalf("a read did not go to the read pool: %d, %v", v, err)
	}
}
