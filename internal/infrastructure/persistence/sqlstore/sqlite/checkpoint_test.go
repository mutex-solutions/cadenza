package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// fill commits n new settings with large values, growing the log. Keys
// start with prefix: rewriting a row with the same value writes no pages.
func fill(t *testing.T, s *Store, prefix string, n int) {
	t.Helper()
	ctx := context.Background()
	for i := range n {
		if err := s.Settings().SetSetting(ctx, fmt.Sprintf("%s-%d", prefix, i), strings.Repeat("x", 4000)); err != nil {
			t.Fatal(err)
		}
	}
}

// newTestCheckpointer is a checkpointer on its own connection to the
// store's file that restarts logs longer than restartAt pages. It does not
// tick; tests call pass. The store's own checkpointer is stopped first:
// two checkpointers on one file race for SQLite's checkpoint lock and make
// these tests flaky under load.
func newTestCheckpointer(t *testing.T, s *Store, path string, restartAt int64) *checkpointer {
	t.Helper()
	if bg := s.p.Upkeep(); bg != nil {
		bg.Stop()
		s.p.Run(nil)
	}
	c, err := openPool(path, nil, 1, roleCheckpointer)
	if err != nil {
		t.Fatal(err)
	}
	cp := newCheckpointer(c, s.p, slog.New(slog.DiscardHandler), restartAt)
	t.Cleanup(cp.Stop)
	return cp
}

func logPages(t *testing.T, cp *checkpointer) int64 {
	t.Helper()
	st, err := cp.checkpoint(context.Background(), "PASSIVE")
	if err != nil {
		t.Fatal(err)
	}
	return st.logPages
}

// Commits never checkpoint: only the checkpointer copies the log.
func TestCommitsDoNotCheckpoint(t *testing.T) {
	s, _ := openFile(t)
	var limit int
	if err := s.p.Write.QueryRow(`PRAGMA wal_autocheckpoint`).Scan(&limit); err != nil || limit != 0 {
		t.Fatalf("writer wal_autocheckpoint = %d, %v; want 0", limit, err)
	}
}

// A reader holding a snapshot keeps a passive checkpoint from finishing, so
// on its own the log would never restart. Once that reader is done, a pass
// restarts the log: the next commit writes from the start of the file.
func TestPassRestartsALongLog(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 10)
	fill(t, s, "before", 50)

	reader := holdSnapshot(t, s.p.Read)
	fill(t, s, "during", 50)
	st, err := cp.checkpoint(ctx, "PASSIVE")
	if err != nil {
		t.Fatal(err)
	}
	if st.copiedPages >= st.logPages {
		t.Fatalf("a passive checkpoint copied the whole log (%d of %d pages) past an open reader", st.copiedPages, st.logPages)
	}
	if err := reader.Rollback(); err != nil {
		t.Fatal(err)
	}

	if err := cp.pass(ctx); err != nil {
		t.Fatal(err)
	}
	fill(t, s, "after", 1)
	if n := logPages(t, cp); n > 10 {
		t.Fatalf("log has %d pages after a pass and one commit; it did not restart", n)
	}
}

// Under a steady stream of overlapping reads and writes there is never a
// moment without a reader on an old snapshot. The restart still succeeds,
// every time, because it holds new reads back while the running ones finish
// (TestRestartHoldsNewReadsBack).
func TestRestartSucceedsUnderSteadyReadsAndWrites(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 10)
	seedRows(ctx, t, s, 3000)
	// The longest scan so far, in nanoseconds.
	var slowest atomic.Int64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			scanUntil(ctx, t, s, &slowest, stop)
		}()
	}
	writes := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		writeUntil(ctx, t, s, writes, stop)
	}()
	defer func() {
		close(stop)
		wg.Wait()
	}()
	for round := range 5 {
		for range 100 {
			<-writes
		}
		// With the read pause a restart waits for the running scans to end, so
		// give it a few scans' time. They are measured under this same load: a
		// scan alone is several times faster than eight at once on a busy
		// machine.
		for slowest.Load() == 0 {
			<-writes
		}
		cp.wait = restartScans * time.Duration(slowest.Load())
		restarted, err := cp.pauseAndRestart(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !restarted {
			t.Fatalf("round %d: the log did not restart under steady load", round)
		}
	}
}

// While a restart waits for a running read, a read that comes in waits too:
// it finishes only after the restart, so the log always gets its moment
// without readers.
func TestRestartHoldsNewReadsBack(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 10)
	cp.wait = time.Minute
	fill(t, s, "before", 20)
	running := holdSnapshot(t, s.p.Read)
	defer running.Rollback() // for a failure; the test ends it itself
	fill(t, s, "during", 20)

	const none = -1
	cp.stats.logPages.Store(none)
	type result struct {
		restarted bool
		err       error
	}
	restart := make(chan result, 1)
	go func() {
		restarted, err := cp.pauseAndRestart(ctx)
		restart <- result{restarted, err}
	}()
	// The first try is over, so the pause holds.
	for deadline := time.Now().Add(30 * time.Second); cp.stats.logPages.Load() == none; {
		if time.Now().After(deadline) {
			t.Fatal("the restart never tried")
		}
		time.Sleep(time.Millisecond)
	}
	read := make(chan error, 1)
	go func() {
		var n int
		read <- s.p.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings`).Scan(&n)
	}()
	select {
	case err := <-read:
		t.Fatalf("a new read went ahead while the restart waited (err %v)", err)
	case r := <-restart:
		t.Fatalf("the restart ended while a read still used the log: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
	if err := running.Rollback(); err != nil {
		t.Fatal(err)
	}
	if r := <-restart; r.err != nil || !r.restarted {
		t.Fatalf("after the running read ended: restarted %v, %v", r.restarted, r.err)
	}
	if err := <-read; err != nil {
		t.Fatal(err)
	}
}

func seedRows(ctx context.Context, t *testing.T, s *Store, n int) {
	t.Helper()
	err := s.Account().InTx(ctx, func(r account.Repo) error {
		for i := range n {
			if err := r.SetSetting(ctx, fmt.Sprintf("seed-%d", i), strings.Repeat("x", 3000)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// restartScans is how many scans' time the restart under steady load gets.
const restartScans = 5

// scanUntil reads the whole table again and again until stop, keeping the
// longest scan's time in slowest.
func scanUntil(ctx context.Context, t *testing.T, s *Store, slowest *atomic.Int64, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
		}
		began := time.Now()
		var n int
		if err := s.p.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE value LIKE '%y%'`).Scan(&n); err != nil {
			t.Error(err)
			return
		}
		took := int64(time.Since(began))
		for {
			old := slowest.Load()
			if took <= old || slowest.CompareAndSwap(old, took) {
				break
			}
		}
	}
}

// writeUntil commits one setting after another, sending on writes after
// each, until stop.
func writeUntil(ctx context.Context, t *testing.T, s *Store, writes chan<- struct{}, stop <-chan struct{}) {
	for i := 0; ; i++ {
		if err := s.Settings().SetSetting(ctx, fmt.Sprintf("w-%d", i), strings.Repeat("z", 3000)); err != nil {
			t.Error(err)
			return
		}
		select {
		case writes <- struct{}{}:
		case <-stop:
			return
		}
	}
}

// A short log is copied but not restarted, so writers never pause for it.
func TestPassLeavesAShortLog(t *testing.T) {
	s, path := openFile(t)
	cp := newTestCheckpointer(t, s, path, 1000)
	fill(t, s, "few", 5)
	unlock, err := s.p.LockWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	// With the right to write held elsewhere, a pass that tried to restart
	// would wait for it; this one only copies.
	if err := cp.pass(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// A pass writes the pages it copied to disk before it holds anyone, so the
// restart's pause has almost nothing left to write: a commit made while the
// file syncs goes through, which it could not were writers already held.
func TestPassSyncsTheDatabaseFileBeforeItHoldsWriters(t *testing.T) {
	s, path := openFile(t)
	cp := newTestCheckpointer(t, s, path, 10)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var syncs int
	cp.syncFile = func() error {
		syncs++
		return s.Settings().SetSetting(ctx, "meanwhile", strings.Repeat("m", syncs))
	}
	fill(t, s, "before", 50)
	restarts := cp.stats.restarts.Load()
	if err := cp.pass(ctx); err != nil {
		t.Fatal(err)
	}
	if syncs != 1 || cp.stats.restarts.Load() != restarts+1 {
		t.Fatalf("a pass over a long log synced %d times and restarted %d times; want once each",
			syncs, cp.stats.restarts.Load()-restarts)
	}
}

// Only a pass that copied pages syncs, so an idle server leaves its disk alone.
func TestPassSyncsOnlyWhatItCopied(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 1000)
	var syncs int
	cp.syncFile = func() error { syncs++; return nil }
	for round, want := range []int{1, 1, 2} {
		if round != 1 {
			// More each time: a log that starts again is told from the last one by its length.
			fill(t, s, fmt.Sprintf("round-%d", round), 5+10*round)
		}
		if err := cp.pass(ctx); err != nil {
			t.Fatal(err)
		}
		if syncs != want {
			t.Fatalf("after pass %d: %d syncs, want %d", round+1, syncs, want)
		}
	}
}

// A database file that cannot be synced fails the pass, and so /healthz.
func TestPassReportsAFailedSync(t *testing.T) {
	s, path := openFile(t)
	cp := newTestCheckpointer(t, s, path, 1000)
	cp.syncFile = func() error { return errors.New("disk gone") }
	fill(t, s, "some", 5)
	if err := cp.pass(context.Background()); err == nil || !strings.Contains(err.Error(), "disk gone") {
		t.Fatalf("pass: %v, want the sync failure", err)
	}
}

// A store on a file syncs that file; in memory there is nothing to sync.
func TestStoreSyncsItsOwnFile(t *testing.T) {
	s, _ := openFile(t)
	cp, ok := s.p.Upkeep().(*checkpointer)
	if !ok || cp.syncFile == nil {
		t.Fatal("the store's checkpointer does not sync the database file")
	}
	if err := cp.syncFile(); err != nil {
		t.Fatal(err)
	}
	mem, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer mem.Close()
	if f, err := openDatabaseFile(context.Background(), mem); f != nil || err != nil {
		t.Fatalf("a database in memory has a file: %v, %v", f, err)
	}
}

// holdSnapshot starts a read transaction on d and reads, pinning the
// snapshot until the caller ends it.
func holdSnapshot(t *testing.T, d *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestCheckpointerStopsAndReportsErrors(t *testing.T) {
	s, path := openFile(t)
	cp := newTestCheckpointer(t, s, path, 1000)
	cp.start(context.Background(), time.Hour)
	cp.Stop()
	cp.Stop() // twice is harmless
	err := cp.pass(context.Background())
	if err == nil {
		t.Fatal("a pass on a stopped checkpointer succeeded")
	}
	cp.setErr(err)
	if !errors.Is(cp.Err(), err) {
		t.Fatalf("Err() = %v, want the last failure", cp.Err())
	}
}

// A reader that never ends keeps the log from restarting. Each pass gives up
// quietly until it has missed maxMissedRestarts times in a row; then it fails.
func TestPassReportsALogThatCannotRestart(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 10)
	cp.hardLimit = 1 << 30
	fill(t, s, "before", 20)
	reader := holdSnapshot(t, s.p.Read)
	defer reader.Rollback()
	fill(t, s, "during", 20)
	for i := 1; i < maxMissedRestarts; i++ {
		if err := cp.pass(ctx); err != nil {
			t.Fatalf("pass %d failed before %d misses: %v", i, maxMissedRestarts, err)
		}
	}
	err := cp.pass(ctx)
	if err == nil || !strings.Contains(err.Error(), "could not restart 10 times in a row") {
		t.Fatalf("pass %d: %v, want the cannot-restart error", maxMissedRestarts, err)
	}
}

// Past the hard limit the first miss is reported.
func TestPassReportsALogPastTheHardLimit(t *testing.T) {
	s, path := openFile(t)
	cp := newTestCheckpointer(t, s, path, 10)
	cp.hardLimit = 20
	fill(t, s, "before", 20)
	reader := holdSnapshot(t, s.p.Read)
	defer reader.Rollback()
	fill(t, s, "during", 20)
	if err := cp.pass(context.Background()); err == nil {
		t.Fatal("a log past the hard limit that cannot restart was not reported")
	}
}

// A failure is logged once, not at every tick, and so is the recovery; Err
// follows the last pass.
func TestTickLogsChangesAndKeepsTheError(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 10)
	var out strings.Builder
	cp.log = slog.New(slog.NewTextHandler(&out, nil))
	cp.hardLimit = 20
	fill(t, s, "before", 20)
	reader := holdSnapshot(t, s.p.Read)
	fill(t, s, "during", 20)
	cp.tick(ctx)
	cp.tick(ctx)
	if cp.Err() == nil || strings.Count(out.String(), "sqlite checkpoint failing") != 1 {
		t.Fatalf("after two failing ticks: err %v, log %q", cp.Err(), out.String())
	}
	if err := reader.Rollback(); err != nil {
		t.Fatal(err)
	}
	cp.tick(ctx)
	if cp.Err() != nil || !strings.Contains(out.String(), "sqlite checkpoints work again") {
		t.Fatalf("after the reader left: err %v, log %q", cp.Err(), out.String())
	}
}
