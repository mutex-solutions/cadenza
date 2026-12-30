package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
)

// Store is an open Postgres database.
type Store struct {
	*store.Store
	p *sqlstore.Pools
	// writerLost is the active claim's loss channel.
	writerLost  <-chan error
	writerFence *openWriterFence
}

func newStore(p *sqlstore.Pools) *Store {
	fence := newOpenWriterFence()
	return &Store{p: p, writerFence: fence,
		Store: store.New(p, store.Engine{Dialect: dialect, FillHold: fillHold, Statement: statement, Fence: fence})}
}

// Open connects to Postgres at url, takes the writer lock and applies the
// schema. A second server on the same database is refused before any
// migration runs.
func Open(ctx context.Context, url string) (*Store, error) {
	return OpenWrapped(ctx, url, nil)
}

// OpenWrapped is Open with the database driver wrapped by wrap (benchmarks
// count queries this way). A nil wrap is the plain driver.
func OpenWrapped(ctx context.Context, url string, wrap sqlstore.DriverWrapper) (*Store, error) {
	sdb, err := openDB(url, wrap)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	sdb.SetMaxOpenConns(16)
	configureBurst(sdb)
	if err := sdb.PingContext(ctx); err != nil {
		sdb.Close()
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	pools := sqlstore.SharedPool(sdb)
	pools.Address = address(url)
	s := newStore(pools)
	conn, err := s.takeWriterConn(ctx)
	if err != nil {
		return nil, errors.Join(err, pools.Close())
	}
	s.writerFence.hold(conn)
	var unfinished bool
	err = sdb.QueryRowContext(ctx, unfinishedQuery).Scan(&unfinished)
	if err := refuseUnfinished(unfinished, err); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	if err := sqlstore.Migrate(ctx, sdb, "postgres"); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func configureBurst(sdb interface {
	SetMaxIdleConns(int)
	SetConnMaxIdleTime(time.Duration)
}) {
	// Reuse connections across bursts rather than repeating the handshake
	// and session setup. Release them when traffic subsides.
	sdb.SetMaxIdleConns(10)
	sdb.SetConnMaxIdleTime(5 * time.Second)
}

// WriterWait is how long opening waits for a writer lock another session
// holds. A server restarted right after it died finds its old session still
// holding the lock until Postgres ends it (keepalives, idle_session_timeout);
// waiting a little longer than that lets the restart recover by itself.
type WriterWait struct {
	For   time.Duration // 0 refuses at once
	Every time.Duration // between attempts
	Log   *slog.Logger
}

// OpenWaiting is OpenWrapped that, while another session holds the writer
// lock, tries again every w.Every for up to w.For, logging who holds it.
func OpenWaiting(ctx context.Context, url string, wrap sqlstore.DriverWrapper, w WriterWait) (*Store, error) {
	return waitForWriter(ctx, w, time.Now, sleepContext, func(ctx context.Context) (*Store, error) {
		return OpenWrapped(ctx, url, wrap)
	})
}

// waitForWriter calls open until it succeeds, fails for another reason than
// a held writer lock, or w.For has passed.
func waitForWriter[T any](ctx context.Context, w WriterWait, now func() time.Time,
	sleep func(context.Context, time.Duration) error, open func(context.Context) (T, error)) (T, error) {
	deadline := now().Add(w.For)
	for {
		v, err := open(ctx)
		if err == nil || !errors.Is(err, sqlstore.ErrOtherWriter) {
			return v, err
		}
		left := deadline.Sub(now())
		if left <= 0 {
			return v, err
		}
		if w.Log != nil {
			w.Log.Warn("the database writer lock is held by another session; waiting for it to be released",
				"error", err, "gives_up_in", left.Round(time.Second).String())
		}
		if serr := sleep(ctx, min(w.Every, left)); serr != nil {
			return v, errors.Join(err, serr)
		}
	}
}
