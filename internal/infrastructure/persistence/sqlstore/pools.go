package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// Transaction runs statements and reads rows without exposing commit or rollback.
type Transaction interface {
	Execer
	rowQuerier
}

// Pools routes statements to two connection pools: transactions and writes
// go to Write, plain reads to Read. On SQLite, which allows one writer at a
// time, Write is a single connection and writers queue for it here, in Go
// and in arrival order, instead of holding a pooled connection while SQLite
// makes them sleep and retry; readers never wait behind them. Pause stops
// writers and new reads for a moment, for upkeep that needs the database to
// itself (restarting SQLite's write-ahead log). On Postgres both are the same
// pool and nothing is serialized. Pools satisfies sqlc's DBTX for both engines.
type Pools struct {
	Write *sql.DB
	Read  *sql.DB
	// Address is where the database server is (Postgres); "" on SQLite.
	Address string
	// gate holds the right to write; nil when writes are not serialized.
	gate chan struct{}
	// reads is held shared while a read starts, and exclusively by Pause.
	reads sync.RWMutex
	// readSlots caps reads starting at once at the read pool's connections,
	// so Pause waits for at most one starting read per connection rather
	// than a whole backlog queued for one.
	readSlots chan struct{}
	// bg is background upkeep (SQLite's checkpointer), or nil.
	bg Background
	// held closes after both pools, or is nil.
	held io.Closer
	// wrote is when a write last succeeded; nil before the first.
	wrote atomic.Pointer[time.Time]
}

// Background is upkeep that runs beside the pools: it stops before they
// close, and its last failure makes Ping fail.
type Background interface {
	Stop()
	Err() error
}

// SharedPool is one pool for reads and writes, with no serialization
// (Postgres).
func SharedPool(db *sql.DB) *Pools { return &Pools{Write: db, Read: db} }

// SerialWriter routes reads to read, which has readers connections, and
// writes to write, one writer at a time (SQLite).
func SerialWriter(write, read *sql.DB, readers int) *Pools {
	return &Pools{Write: write, Read: read, gate: make(chan struct{}, 1), readSlots: make(chan struct{}, readers)}
}

// Run attaches background upkeep, already started, to the pools.
func (p *Pools) Run(bg Background) { p.bg = bg }

// Hold keeps c open until both pools have closed, then closes it.
func (p *Pools) Hold(c io.Closer) { p.held = c }

// Upkeep is the background upkeep Run attached, or nil.
func (p *Pools) Upkeep() Background { return p.bg }

// LockWrite waits for the right to write, in arrival order, or for ctx to
// end. The caller must call unlock exactly once when its write is done.
func (p *Pools) LockWrite(ctx context.Context) (unlock func(), err error) {
	if p.gate == nil {
		return func() {}, nil
	}
	select {
	case p.gate <- struct{}{}:
	default:
		defer tracework.Queued(ctx, time.Now())
		select {
		case p.gate <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		<-p.gate
		return nil, err
	}
	return func() { <-p.gate }, nil
}

// Pause waits for the right to write and keeps new reads from starting, so
// the reads already running finish and nothing new begins. The caller must
// call resume exactly once.
func (p *Pools) Pause(ctx context.Context) (resume func(), err error) {
	unlock, err := p.LockWrite(ctx)
	if err != nil {
		return nil, err
	}
	p.reads.Lock()
	return func() {
		p.reads.Unlock()
		unlock()
	}, nil
}

// Begin starts a transaction on the write pool, holding the right to write
// until done is called (after Commit or Rollback).
func (p *Pools) Begin(ctx context.Context) (tx *sql.Tx, done func(), err error) {
	unlock, err := p.LockWrite(ctx)
	if err != nil {
		return nil, nil, err
	}
	tx, err = p.Write.BeginTx(ctx, nil)
	if err != nil {
		unlock()
		return nil, nil, err
	}
	return tx, unlock, nil
}

// ReadSnapshot runs fn's reads on the database as it is at one moment,
// whatever is written meanwhile.
func (p *Pools) ReadSnapshot(ctx context.Context, d Dialect, fn func(Querier) error) error {
	opts := &sql.TxOptions{ReadOnly: true}
	if d == Postgres {
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := p.beginRead(ctx, opts)
	if err != nil {
		return Fault(err, "begin reading")
	}
	defer func() { _ = tx.Rollback() }()
	return fn(tx)
}

// beginRead starts a read transaction. The moment it sees is that of its
// first query, so it makes one while it holds the right to start a read.
func (p *Pools) beginRead(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	done, err := p.startRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	tx, err := p.Read.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		return nil, errors.Join(err, tx.Rollback())
	}
	return tx, nil
}

// ExecContext runs a write outside a transaction.
func (p *Pools) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	unlock, err := p.LockWrite(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	res, err := p.Write.ExecContext(ctx, query, args...)
	if err == nil && ChangedRows(query, res) {
		p.Wrote()
	}
	return res, LostWrite(err)
}

// ChangedRows checks the result of an executed write. A SELECT used to
// take a lock can also report affected rows.
func ChangedRows(query string, res sql.Result) bool {
	if isRead(query) {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n > 0
}

// Wrote records a successful change after its statement or transaction ends.
func (p *Pools) Wrote() {
	now := time.Now()
	p.wrote.Store(&now)
}

// LastWrite is when a write last succeeded, zero before the first.
func (p *Pools) LastWrite() time.Time {
	if t := p.wrote.Load(); t != nil {
		return *t
	}
	return time.Time{}
}

// PrepareContext prepares on the write pool, where any statement may run.
func (p *Pools) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	unlock, err := p.LockWrite(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return p.Write.PrepareContext(ctx, query)
}

// QueryContext runs a plain SELECT on the read pool and anything else (an
// INSERT … RETURNING arrives as a query too) on the write pool. How such a
// write ended may show only as its rows are read: whoever reads them passes
// that error through LostWrite, here and for QueryRowContext.
func (p *Pools) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if !isRead(query) {
		unlock, err := p.LockWrite(ctx)
		if err != nil {
			return nil, err
		}
		// The rows keep the one write connection until they close, so later
		// writers still wait for them after the lock is given back.
		defer unlock()
		rows, err := p.Write.QueryContext(ctx, query, args...)
		if err != nil && writeKeyword.MatchString(query) {
			err = LostWrite(err)
		}
		return rows, err
	}
	done, err := p.startRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return p.Read.QueryContext(ctx, query, args...)
}

// QueryRowContext is QueryContext for one row.
func (p *Pools) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if !isRead(query) {
		unlock, err := p.LockWrite(ctx)
		if err != nil {
			// ctx has ended: the row carries its error.
			return p.Write.QueryRowContext(ctx, query, args...)
		}
		defer unlock()
		return p.Write.QueryRowContext(ctx, query, args...)
	}
	done, err := p.startRead(ctx)
	if err != nil {
		// ctx has ended: the row carries its error.
		return p.Read.QueryRowContext(ctx, query, args...)
	}
	defer done()
	return p.Read.QueryRowContext(ctx, query, args...)
}

// startRead waits until a read may start: a slot is free and no Pause is
// on. The caller calls done once the statement has started; its rows may
// still be read after that.
func (p *Pools) startRead(ctx context.Context) (done func(), err error) {
	if p.readSlots == nil {
		return func() {}, nil
	}
	select {
	case p.readSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	p.reads.RLock()
	return func() {
		p.reads.RUnlock()
		<-p.readSlots
	}, nil
}

// Ping checks both pools reach the database and background upkeep works.
func (p *Pools) Ping(ctx context.Context) error {
	// Upkeep first: what it found broken is known without waiting for a
	// connection, which a busy database may not give in time.
	if p.bg != nil {
		if err := p.bg.Err(); err != nil {
			return err
		}
	}
	if err := p.Write.PingContext(ctx); err != nil {
		return err
	}
	return p.Read.PingContext(ctx)
}

// Close stops background work and closes both pools.
func (p *Pools) Close() error {
	if p.bg != nil {
		p.bg.Stop()
	}
	var err error
	if p.Read == p.Write {
		err = p.Write.Close()
	} else {
		// Close the readers first: the last connection to close checkpoints the
		// write-ahead log into the database file, and that is the writer's job.
		err = errors.Join(p.Read.Close(), p.Write.Close())
	}
	if p.held != nil {
		err = errors.Join(err, p.held.Close())
	}
	return err
}

// isRead reports whether query is a plain SELECT, after any leading
// comments (sqlc starts every query with "-- name: …").
func isRead(query string) bool {
	q := strings.TrimSpace(query)
	for strings.HasPrefix(q, "--") {
		end := strings.IndexByte(q, '\n')
		if end < 0 {
			return false
		}
		q = strings.TrimSpace(q[end+1:])
	}
	const kw = "SELECT"
	return len(q) > len(kw) && strings.EqualFold(q[:len(kw)], kw) && !isIdentChar(q[len(kw)])
}

// WITH can introduce a read or a write. Match whole keywords, not column
// names such as updated_at or deleted_at.
var writeKeyword = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE)\b`)

func isIdentChar(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
