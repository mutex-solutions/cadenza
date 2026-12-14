package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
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
// tick; tests call pass.
func newTestCheckpointer(t *testing.T, s *Store, path string, restartAt int64) *checkpointer {
	t.Helper()
	c, err := openPool(path, nil, 1, roleCheckpointer)
	if err != nil {
		t.Fatal(err)
	}
	cp := newCheckpointer(c, s.p, restartAt)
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

// Under a steady stream of reads and writes there is never a moment without
// a reader on an old snapshot; the pass still restarts the log, because it
// holds new reads back while the running ones finish.
func TestPassRestartsUnderSteadyLoad(t *testing.T) {
	s, path := openFile(t)
	ctx := context.Background()
	cp := newTestCheckpointer(t, s, path, 10)
	fill(t, s, "before", 50)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				if _, err := s.Settings().GetSetting(ctx, fmt.Sprintf("before-%d", i%50)); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	fill(t, s, "during", 50)
	st, err := cp.checkpoint(ctx, "PASSIVE")
	if err != nil {
		t.Fatal(err)
	}
	if err := cp.pass(ctx); err != nil {
		t.Fatal(err)
	}
	fill(t, s, "after", 1)
	n := logPages(t, cp)
	close(stop)
	wg.Wait()
	if n > 10 {
		t.Fatalf("log has %d pages (was %d) after a pass under load and one commit; it did not restart", n, st.logPages)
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
