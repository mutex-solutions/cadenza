package postgres

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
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
	first := openForTest(t, url)
	release, err := first.ClaimWriter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, url); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second store open while the first runs: want the one-writer error, got %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	second := openForTest(t, url)
	again, err := second.ClaimWriter(ctx)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

// Open takes the writer lock before migrating, so a second server is
// refused before it can touch the first server's schema.
func TestOpenRefusesASecondStoreWhileFirstRuns(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	first := openForTest(t, url)
	if _, err := Open(ctx, url); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second open before a claim: want the one-writer error, got %v", err)
	}
	release, err := first.ClaimWriter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := release(); err != nil {
			t.Errorf("release: %v", err)
		}
	}()
	if _, err := Open(ctx, url); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second open while the first serves: want the one-writer error, got %v", err)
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
	pid := lockPID(context.Background(), t, admin)
	if _, err := admin.ExecContext(context.Background(), "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the killed backend to let go of the lock", func() bool { return len(lockPIDs(context.Background(), t, admin)) == 0 })
	wake <- time.Now()
	waitFor(t, "the writer lock to be taken again", func() bool {
		pids := lockPIDs(context.Background(), t, admin)
		return len(pids) == 1 && pids[0] != pid
	})
	select {
	case err := <-s.WriterLost():
		t.Fatalf("claim lost after reconnecting: %v", err)
	default:
	}
	if _, err := Open(context.Background(), url); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("another store open after the reconnect: %v", err)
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
	pid := lockPID(context.Background(), t, admin)
	if _, err := admin.ExecContext(context.Background(), "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the killed backend to let go of the lock", func() bool { return len(lockPIDs(context.Background(), t, admin)) == 0 })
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

// A write transaction checks that the advisory lock is still held by the
// dedicated lock connection's backend. When that connection dies and another
// session takes the lock, writes are refused before the monitor notices;
// once the lock is reclaimed, writes work again.
func TestClaimWriterRefusesWritesWhileLockIsLost(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	admin := openAdmin(t, url)
	s := openForTest(t, url)
	wake := make(chan time.Time, 1)
	release, err := s.claimWriter(ctx, time.Hour, wake)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := release(); err != nil {
			t.Errorf("release: %v", err)
		}
	})
	const owner = kernel.OwnerID("o_writer")
	if err := writeLevel(ctx, s, owner, permissiondomain.LevelOwnWork); err != nil {
		t.Fatalf("write with the lock held: %v", err)
	}
	other, pid := killLockAndTakeAsOther(ctx, t, admin)
	err = writeLevel(ctx, s, owner, permissiondomain.LevelEverything)
	if err == nil || !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "writer lock") {
		t.Fatalf("write while another session holds the lock: %v", err)
	}
	if level := mustLevel(ctx, t, s, owner); level != permissiondomain.LevelOwnWork {
		t.Fatalf("the refused write changed the level: %d", level)
	}
	releaseOtherLock(ctx, t, other)
	wake <- time.Now()
	waitFor(t, "the writer lock to be taken again", func() bool {
		pids := lockPIDs(ctx, t, admin)
		return len(pids) == 1 && pids[0] != pid
	})
	if err := writeLevel(ctx, s, owner, permissiondomain.LevelEverything); err != nil {
		t.Fatalf("write after reacquiring the writer lock: %v", err)
	}
	if level := mustLevel(ctx, t, s, owner); level != permissiondomain.LevelEverything {
		t.Fatalf("the level after the reacquired write: %d", level)
	}
	select {
	case err := <-s.WriterLost():
		t.Fatalf("claim lost after reacquiring: %v", err)
	default:
	}
}

func writeLevel(ctx context.Context, s *Store, owner kernel.OwnerID, level permissiondomain.Level) error {
	return s.Permission().InTx(ctx, func(r permission.Repo) error {
		return r.SetLevel(ctx, owner, level, time.Unix(0, 0))
	})
}

func mustLevel(ctx context.Context, t *testing.T, s *Store, owner kernel.OwnerID) permissiondomain.Level {
	t.Helper()
	level, err := s.Permission().GetLevel(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	return level
}

func killLockAndTakeAsOther(ctx context.Context, t *testing.T, admin *sql.DB) (*sql.Conn, int) {
	t.Helper()
	pid := lockPID(ctx, t, admin)
	if _, err := admin.ExecContext(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the killed backend to let go of the lock", func() bool { return len(lockPIDs(ctx, t, admin)) == 0 })
	other, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got bool
	if err := other.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", writerLockKey).Scan(&got); err != nil || !got {
		t.Fatalf("taking the lock as another session: got %v, err %v", got, err)
	}
	return other, pid
}

func releaseOtherLock(ctx context.Context, t *testing.T, conn *sql.Conn) {
	t.Helper()
	var unlocked bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_advisory_unlock($1)", writerLockKey).Scan(&unlocked); err != nil || !unlocked {
		t.Fatalf("releasing the other session's lock: %v, %v", unlocked, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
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
func lockPIDs(ctx context.Context, t *testing.T, db *sql.DB) []int {
	t.Helper()
	rows, err := db.QueryContext(ctx,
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

func lockPID(ctx context.Context, t *testing.T, db *sql.DB) int {
	t.Helper()
	pids := lockPIDs(ctx, t, db)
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
