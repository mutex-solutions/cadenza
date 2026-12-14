package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore"
)

// Checkpoint settings. SQLite's own checkpoint runs inside whichever commit
// pushes the write-ahead log past 1,000 pages, so that write pays for copying
// pages and syncing the database file; and while readers keep arriving it can
// never copy the whole log, so the log is never restarted and grows without
// end (issue #31). The server turns it off and checkpoints from here instead.
const (
	// checkpointEvery is how often the log is copied into the database.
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
)

// checkpointer copies the log into the database file in the background, on
// its own connection so writers carry on meanwhile, and restarts the log
// when it has grown, holding the right to write so no commit interleaves.
type checkpointer struct {
	db         *sql.DB
	pools      *sqlstore.Pools
	restartAt  int64
	running    bool // start was called
	stopOnce   sync.Once
	stopSignal chan struct{}
	stopped    chan struct{}

	mu  sync.Mutex
	err error
}

func newCheckpointer(db *sql.DB, pools *sqlstore.Pools, restartAt int64) *checkpointer {
	return &checkpointer{db: db, pools: pools, restartAt: restartAt, stopSignal: make(chan struct{}),
		stopped: make(chan struct{})}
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
				c.setErr(c.pass(ctx))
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
func (c *checkpointer) pass(ctx context.Context) error {
	st, err := c.checkpoint(ctx, "PASSIVE")
	if err != nil || st.logPages <= c.restartAt {
		return err
	}
	resume, err := c.pools.Pause(ctx)
	if err != nil {
		return err
	}
	defer resume()
	return c.restart(ctx, time.Now().Add(restartWait))
}

// restart copies the rest of the log and restarts it, retrying while
// readers still use it until deadline. Giving up is not an error: the next
// tick tries again.
func (c *checkpointer) restart(ctx context.Context, deadline time.Time) error {
	for {
		st, err := c.checkpoint(ctx, "RESTART")
		if err != nil || !st.busy || time.Now().After(deadline) {
			return err
		}
		time.Sleep(restartPoll)
	}
}

// walState is what PRAGMA wal_checkpoint reports.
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
	return st, nil
}
