package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// Checkpoint settings. SQLite's own checkpoint runs inside whichever commit
// pushes the write-ahead log past 1,000 pages, so that write pays for copying
// pages and syncing the database file; and while readers keep arriving it can
// never copy the whole log, so the log is never restarted and grows without
// end. The server turns it off and checkpoints from here instead.
const (
	checkpointEvery = time.Second
	// restartOverPages: a log longer than this after copying is restarted
	// from the beginning, pausing writers for a moment (64 MB at 4 KB pages).
	restartOverPages = 16384
	// walSizeLimit is the size the log file is cut back to when it restarts.
	walSizeLimit = 64 << 20
	// A restart waits for the readers still using the log. SQLite's own wait
	// sleeps in steps of milliseconds while writers queue, so the checkpoint
	// connection does not wait (busy_timeout 0) and the restart is retried
	// every restartPoll instead, for at most restartWait; when readers take
	// longer, it is tried again at the next tick.
	restartPoll = 200 * time.Microsecond
	restartWait = 50 * time.Millisecond
	// A log that cannot restart grows, and reads slow down with it. The store
	// reports it (Ping fails, so /healthz does) after maxMissedRestarts
	// passes in a row could not restart it, or at once when it is
	// hardLimitFactor times the restart threshold (256 MB at 4 KB pages).
	maxMissedRestarts = 10
	hardLimitFactor   = 4
)

// checkpointer copies the log into the database file in the background, on
// its own connection so writers carry on meanwhile, and restarts the log
// when it has grown, holding the right to write so no commit interleaves.
type checkpointer struct {
	db         *sql.DB
	pools      *sqlstore.Pools
	log        *slog.Logger
	restartAt  int64         // restart a log longer than this, in pages
	hardLimit  int64         // report a log longer than this, in pages
	wait       time.Duration // how long a restart may wait for running reads
	missed     int           // passes in a row that could not restart a long log
	running    bool          // start was called
	stopOnce   sync.Once
	stopSignal chan struct{}
	stopped    chan struct{}

	// syncFile writes the database file to disk; nil leaves that to SQLite.
	syncFile func() error
	synced   int64 // pages of the log that were copied at the last sync

	mu  sync.Mutex
	err error

	stats walCounters
}

type walCounters struct {
	logPages atomic.Int64
	passes   atomic.Uint64
	restarts atomic.Uint64
	failures atomic.Uint64
}

func newCheckpointer(db *sql.DB, pools *sqlstore.Pools, log *slog.Logger, restartAt int64) *checkpointer {
	return &checkpointer{db: db, pools: pools, log: log, restartAt: restartAt, hardLimit: hardLimitFactor * restartAt,
		wait: restartWait, stopSignal: make(chan struct{}), stopped: make(chan struct{})}
}

// start checkpoints every interval until Stop. It keeps ctx's values but
// not its end: the checkpointer lives as long as the store.
func (c *checkpointer) start(ctx context.Context, every time.Duration) {
	ctx = context.WithoutCancel(ctx)
	c.running = true
	go func() {
		defer close(c.stopped)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-c.stopSignal:
				return
			case <-t.C:
				c.tick(ctx)
			}
		}
	}()
}

// Stop ends the background loop and closes the checkpoint connection.
func (c *checkpointer) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopSignal)
		if c.running {
			<-c.stopped
		}
		c.setErr(c.db.Close())
	})
}

// tick runs one pass and keeps its outcome for Err, logging when it changes:
// a failure once (not every second), and the recovery.
func (c *checkpointer) tick(ctx context.Context) {
	err := c.pass(ctx)
	c.stats.passes.Add(1)
	if err != nil {
		c.stats.failures.Add(1)
	}
	prev := c.Err()
	c.setErr(err)
	switch {
	case err != nil && prev == nil:
		c.log.Error("sqlite checkpoint failing", "err", err)
	case err == nil && prev != nil:
		c.log.Info("sqlite checkpoints work again")
	}
}

// Err is the last checkpoint's failure, nil after a success.
func (c *checkpointer) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *checkpointer) setErr(err error) {
	c.mu.Lock()
	c.err = err
	c.mu.Unlock()
}

// pass copies what it can without blocking anyone, then restarts the log
// when it is still longer than restartAt pages. Readers that started before
// the log was fully copied keep it from restarting, and under steady load
// there always are some; so for the restart writers and new reads wait (a
// few milliseconds) while the reads already running finish.
//
// A pass that cannot restart the log tries again at the next tick; it fails
// once that has happened maxMissedRestarts times in a row, or when the log is
// past the hard limit.
func (c *checkpointer) pass(ctx context.Context) error {
	st, err := c.checkpoint(ctx, "PASSIVE")
	if err != nil {
		return err
	}
	if err := c.syncCopied(st); err != nil {
		return err
	}
	if st.logPages <= c.restartAt {
		c.missed = 0
		return nil
	}
	restarted, err := c.pauseAndRestart(ctx)
	if err != nil {
		return err
	}
	if restarted {
		c.missed = 0
		return nil
	}
	c.missed++
	if c.missed >= maxMissedRestarts || st.logPages > c.hardLimit {
		return fmt.Errorf("the sqlite write-ahead log has %d pages and could not restart %d times in a row: "+
			"reads that run for a long time keep it in use", st.logPages, c.missed)
	}
	return nil
}

// syncCopied writes the pages a pass copied to disk. SQLite syncs the
// database file only when a checkpoint reaches the end of the log, and while
// commits keep arriving a passive one never does: the copied pages then wait
// in memory for the restart, which would write a whole log's worth to disk
// with every request held. Synced here, with nobody waiting, the restart has
// only the last moment's pages left.
func (c *checkpointer) syncCopied(st walState) error {
	if c.syncFile == nil || st.copiedPages == c.synced {
		return nil
	}
	if err := c.syncFile(); err != nil {
		return fmt.Errorf("sync sqlite database: %w", err)
	}
	c.synced = st.copiedPages
	return nil
}

func (c *checkpointer) pauseAndRestart(ctx context.Context) (restarted bool, err error) {
	resume, err := c.pools.Pause(ctx)
	if err != nil {
		return false, err
	}
	defer resume()
	return c.restart(ctx, time.Now().Add(c.wait))
}

// restart copies the rest of the log and restarts it, retrying while
// readers still use it until deadline. It reports whether it restarted.
func (c *checkpointer) restart(ctx context.Context, deadline time.Time) (restarted bool, err error) {
	for {
		st, err := c.checkpoint(ctx, "RESTART")
		if err != nil {
			return false, err
		}
		if !st.busy {
			c.stats.restarts.Add(1)
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, nil
		}
		time.Sleep(restartPoll)
	}
}

type walState struct {
	busy        bool  // the checkpoint could not finish (readers or a writer in the way)
	logPages    int64 // pages in the log
	copiedPages int64 // pages of the log now in the database file
}

func (c *checkpointer) checkpoint(ctx context.Context, mode string) (walState, error) {
	var st walState
	err := c.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint("+mode+")").Scan(&st.busy, &st.logPages, &st.copiedPages)
	if err != nil {
		return st, fmt.Errorf("checkpoint sqlite log: %w", err)
	}
	c.stats.logPages.Store(st.logPages)
	return st, nil
}

// openDatabaseFile opens the file behind d for syncing; nil when d has none.
// The handle must stay open until every connection to the file has closed:
// closing any handle of a file gives up the locks SQLite holds on it.
func openDatabaseFile(ctx context.Context, d *sql.DB) (*os.File, error) {
	var seq int
	var name, file string
	if err := d.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
		return nil, fmt.Errorf("find the database file: %w", err)
	}
	if file == "" {
		return nil, nil
	}
	return os.OpenFile(file, os.O_RDWR, 0)
}
