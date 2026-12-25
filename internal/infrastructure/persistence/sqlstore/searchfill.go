// Reading the artifacts that were there before search looked inside them, or
// came with an import, while the server runs.

package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// fillList is how many artifacts are listed at once.
	fillList = 1000
	// fillRetry is the pause after an error.
	fillRetry = 10 * time.Second
	// fillTries is how often an artifact may fail before the others go on
	// without it, until the server starts again.
	fillTries = 3
	// fillReport is how often the log says how far it is.
	fillReport = time.Minute
)

// SearchFill puts the artifacts search_read doesn't name into the index of
// search inside the content, the last changed first. An artifact and its mark
// are written in one transaction under the artifact's lock: a stop loses
// nothing, two servers don't read one twice, and one that is deleted before
// its turn stays out.
type SearchFill struct {
	d    Dialect
	hold time.Duration
	read Querier
	inTx func(context.Context, func(*sql.Tx) error) error
	wake chan struct{}
	// wakes counts the calls of Wake, from 1; caughtUp is the count at which
	// there was last nothing to read.
	wakes, caughtUp atomic.Int64
	// failed counts the failures by artifact; only CatchUp uses it.
	failed map[string]int
}

// NewSearchFill reads through read and writes in the transactions inTx makes.
// One takes artifacts for as long as hold: at least one.
func NewSearchFill(d Dialect, hold time.Duration, read Querier, inTx func(context.Context, func(*sql.Tx) error) error) *SearchFill {
	f := &SearchFill{d: d, hold: hold, read: read, inTx: inTx, wake: make(chan struct{}, 1), failed: map[string]int{}}
	f.wakes.Store(1)
	return f
}

// Wake says that artifacts were stored without their words.
func (f *SearchFill) Wake() {
	f.wakes.Add(1)
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

const unread = ` NOT EXISTS (SELECT 1 FROM search_read r WHERE r.thread_id = t.id)`

// Behind tells whether the owner has artifacts search can't look inside yet.
func (f *SearchFill) Behind(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	if f.caughtUp.Load() == f.wakes.Load() {
		return false, nil
	}
	return hasRow(ctx, f.read, bind(f.d, `SELECT 1 FROM threads t WHERE t.owner_id = ? AND`+unread+` LIMIT 1`), string(owner))
}

// Run reads what there is to read, again after every Wake, until ctx ends.
func (f *SearchFill) Run(ctx context.Context, log *slog.Logger) {
	for ctx.Err() == nil {
		var retry <-chan time.Time
		if err := f.CatchUp(ctx, log); err != nil && ctx.Err() == nil {
			log.Warn("reading artifacts for search stopped; it goes on shortly", "error", err)
			retry = time.After(fillRetry)
		}
		select {
		case <-ctx.Done():
		case <-f.wake:
		case <-retry:
		}
	}
}

// CatchUp reads every artifact that is not read. After each transaction it
// rests as long as that took, so other writes have at least half the time.
func (f *SearchFill) CatchUp(ctx context.Context, log *slog.Logger) error {
	began, said, done := time.Now(), time.Now(), 0
	for {
		wakes := f.wakes.Load()
		list, err := f.list(ctx)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			f.caughtUp.Store(wakes)
			if done > 0 {
				log.Info("search looks inside every artifact now", "read", done, "took", time.Since(began).Round(time.Millisecond))
			}
			return nil
		}
		if done == 0 {
			log.Info("reading older artifacts for search; until then their titles are found")
		}
		for len(list) > 0 {
			start := time.Now()
			n, err := f.some(ctx, list)
			if err != nil {
				if n == 0 || ctx.Err() != nil {
					return err
				}
				id := list[n-1].id
				f.failed[id]++
				return fmt.Errorf("artifact %s: %w", id, err)
			}
			list, done = list[n:], done+n
			if time.Since(said) >= fillReport {
				said = time.Now()
				if err := f.report(ctx, log, done); err != nil {
					return err
				}
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Since(start)):
			}
		}
	}
}

func (f *SearchFill) report(ctx context.Context, log *slog.Logger, done int) error {
	rows, err := f.read.QueryContext(ctx, `SELECT COUNT(*) FROM threads t WHERE`+unread)
	if err != nil {
		return err
	}
	var left int
	for rows.Next() {
		if err := rows.Scan(&left); err != nil {
			rows.Close()
			return err
		}
	}
	log.Info("reading older artifacts for search", "read", done, "left", left)
	return closeRows(rows)
}

type unreadThread struct {
	owner kernel.OwnerID
	id    string
}

func (f *SearchFill) list(ctx context.Context) ([]unreadThread, error) {
	rows, err := f.read.QueryContext(ctx, `SELECT t.owner_id, t.id FROM threads t WHERE`+unread+`
ORDER BY t.updated_at DESC, t.id DESC LIMIT `+strconv.Itoa(fillList+len(f.failed)))
	if err != nil {
		return nil, err
	}
	var out []unreadThread
	for rows.Next() {
		var t unreadThread
		if err := rows.Scan(&t.owner, &t.id); err != nil {
			rows.Close()
			return nil, err
		}
		if f.failed[t.id] < fillTries {
			out = append(out, t)
		}
	}
	return out, closeRows(rows)
}

// some reads the first of the artifacts in one transaction, and says how many.
func (f *SearchFill) some(ctx context.Context, list []unreadThread) (int, error) {
	n := 0
	err := f.inTx(ctx, func(tx *sql.Tx) error {
		if f.d == Postgres {
			// A crash may lose the last few, marks and words together, and
			// they are read again: no need to wait for the disk.
			if _, err := tx.ExecContext(ctx, `SET LOCAL synchronous_commit = off`); err != nil {
				return err
			}
		}
		for start := time.Now(); n < len(list); {
			t := list[n]
			n++
			if err := f.one(ctx, tx, t); err != nil {
				return err
			}
			if time.Since(start) >= f.hold {
				return nil
			}
		}
		return nil
	})
	return n, err
}

// one reads an artifact, unless it was deleted or read since it was listed.
func (f *SearchFill) one(ctx context.Context, tx *sql.Tx, t unreadThread) error {
	there, err := lockThread(ctx, tx, f.d, t.owner, t.id)
	if err != nil || !there {
		return err
	}
	if read, err := marked(ctx, tx, f.d, t.id); err != nil || read {
		return err
	}
	return IndexThread(ctx, tx, f.d, t.owner, t.id)
}
