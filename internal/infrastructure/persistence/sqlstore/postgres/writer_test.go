package postgres

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"
)

func openForTest(t *testing.T, url string) *Store {
	t.Helper()
	s, err := Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestClaimWriterAllowsOneServer(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	first, second := openForTest(t, url), openForTest(t, url)
	release, err := first.ClaimWriter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.ClaimWriter(ctx); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second claim: want the one-writer error, got %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	again, err := second.ClaimWriter(ctx)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

func TestClaimWriterRefusesACachedSequence(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s := openForTest(t, url)
	if _, err := s.p.Write.ExecContext(ctx, "ALTER TABLE events ALTER COLUMN seq SET CACHE 20"); err != nil {
		t.Fatal(err)
	}
	_, err := s.ClaimWriter(ctx)
	if err == nil || !strings.Contains(err.Error(), "caches 20 numbers") {
		t.Fatalf("want the sequence cache error, got %v", err)
	}
}

// The held connection is checked while the server runs: after its backend
// is killed and no other server holds the lock, the claim reconnects and
// takes the lock again without a loss signal.
func TestClaimWriterReattachesAfterBackendDies(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	admin := openAdmin(t, url)
	s := openForTest(t, url)
	wake := make(chan time.Time, 1)
	release, err := s.claimWriter(context.Background(), time.Hour, wake)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := release(); err != nil {
			t.Errorf("release: %v", err)
		}
	})
	pid := lockPID(t, admin)
	if _, err := admin.ExecContext(context.Background(), "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the killed backend to let go of the lock", func() bool { return len(lockPIDs(t, admin)) == 0 })
	wake <- time.Now()
	waitFor(t, "the writer lock to be taken again", func() bool {
		pids := lockPIDs(t, admin)
		return len(pids) == 1 && pids[0] != pid
	})
	select {
	case err := <-s.WriterLost():
		t.Fatalf("claim lost after reconnecting: %v", err)
	default:
	}
	other := openForTest(t, url)
	if _, err := other.claimWriter(context.Background(), time.Hour, nil); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("another claim after the reconnect: %v", err)
	}
}

// If another database session takes the writer lock after the held
// connection dies, the claim signals loss with a clear error.
func TestClaimWriterSignalsLossWhenAnotherSessionTakesTheLock(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	admin := openAdmin(t, url)
	s := openForTest(t, url)
	wake := make(chan time.Time, 1)
	release, err := s.claimWriter(context.Background(), time.Hour, wake)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := release(); err != nil {
			t.Errorf("release: %v", err)
		}
	})
	pid := lockPID(t, admin)
	if _, err := admin.ExecContext(context.Background(), "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the killed backend to let go of the lock", func() bool { return len(lockPIDs(t, admin)) == 0 })
	other, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Close() })
	var got bool
	if err := other.QueryRowContext(context.Background(), "SELECT pg_try_advisory_lock($1)", writerLockKey).Scan(&got); err != nil || !got {
		t.Fatalf("taking the lock as another session: got %v, err %v", got, err)
	}
	wake <- time.Now()
	var lost error
	select {
	case lost = <-s.WriterLost():
	case <-time.After(5 * time.Second):
		t.Fatal("no writer-loss signal")
	}
	if lost == nil || !strings.Contains(lost.Error(), "writer lock") || !strings.Contains(lost.Error(), "only one may run at a time") {
		t.Fatalf("loss error = %v", lost)
	}
	if err := release(); err != nil {
		t.Fatalf("release after loss: %v", err)
	}
}

func openAdmin(t *testing.T, url string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}

// lockPIDs are the backends holding the writer lock in the test database.
func lockPIDs(t *testing.T, db *sql.DB) []int {
	t.Helper()
	rows, err := db.QueryContext(context.Background(),
		`SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND objsubid = 1 AND ((classid::bigint << 32) | objid::bigint) = $1`,
		writerLockKey)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var pids []int
	for rows.Next() {
		var pid int
		if err := rows.Scan(&pid); err != nil {
			t.Fatal(err)
		}
		pids = append(pids, pid)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return pids
}

func lockPID(t *testing.T, db *sql.DB) int {
	t.Helper()
	pids := lockPIDs(t, db)
	if len(pids) != 1 {
		t.Fatalf("writer lock held by %v, want one backend", pids)
	}
	return pids[0]
}

// waitFor polls cond until it is true, for Postgres work that finishes just
// after a statement returns (such as a terminated backend exiting).
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
