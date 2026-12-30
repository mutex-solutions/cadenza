package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	driver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
	"github.com/mutex-solutions/cadenza/internal/pkg/diskfull"
)

// Connection pools of a database file. SQLite runs one write at a time, so
// writes share one connection and queue for it in Go (sqlstore.Pools); in WAL
// mode reads never wait for the writer, so they get a pool of their own.
const (
	minReaders = 4
	maxReaders = 16
	// busyTimeoutMs bounds how long a statement waits for a lock held by
	// another process (this one never contends with itself).
	busyTimeoutMs = 5000
)

// Store is an open SQLite database.
type Store struct {
	*store.Store
	p    *sqlstore.Pools
	file *openWriterFence // the lock Open took, or nil in memory
}

func newStore(p *sqlstore.Pools, lock *os.File) *Store {
	s := &Store{p: p}
	engine := store.Engine{Dialect: dialect, FillHold: fillHold}
	if lock != nil {
		s.file = &openWriterFence{file: lock}
		engine.Fence = s.file
	}
	s.Store = store.New(p, engine)
	return s
}

// Open opens (creating if needed) the database file at path and applies the
// schema. Use ":memory:" for a private in-memory database (tests).
func Open(ctx context.Context, path string) (*Store, error) {
	return OpenWrapped(ctx, path, nil, nil)
}

// OpenWrapped is Open with the database driver wrapped by wrap (benchmarks
// count queries this way) and log for background upkeep (default
// slog.Default()). A nil wrap is the plain driver.
func OpenWrapped(ctx context.Context, path string, wrap sqlstore.DriverWrapper, log *slog.Logger) (*Store, error) {
	st, err := openWrapped(ctx, path, wrap, log, nil)
	var dbErr *driver.Error
	if errors.As(err, &dbErr) {
		switch dbErr.Code() & 0xff {
		case sqlite3.SQLITE_NOTADB, sqlite3.SQLITE_CORRUPT:
			file, _, _ := strings.Cut(path, "?")
			return nil, fmt.Errorf("cannot read %q (%w); check CADENZA_DATABASE and, if the file is damaged, stop the server and run cadenza-server restore BACKUP --force with your last good backup in place of BACKUP", file, err)
		}
	}
	return st, err
}

// openWrapped is OpenWrapped taking ownership of held, an already locked
// database lock file (used by Restore). It takes the writer lock before
// migrations so a second server is refused before it can touch the schema.
func openWrapped(ctx context.Context, path string, wrap sqlstore.DriverWrapper, log *slog.Logger, held *os.File) (*Store, error) {
	s, err := openHeld(ctx, path, wrap, log, held)
	if err != nil {
		return nil, whyNotOpen(path, err, diskfull.Under)
	}
	return s, nil
}

func openHeld(ctx context.Context, path string, wrap sqlstore.DriverWrapper, log *slog.Logger, held *os.File) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}
	if err := makeReady(path, held != nil); err != nil {
		if held != nil {
			err = errors.Join(err, held.Close())
		}
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	pools, err := openPools(ctx, path, wrap, log)
	if err != nil {
		if held != nil {
			err = errors.Join(err, held.Close())
		}
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := pools.Ping(ctx); err != nil {
		if held != nil {
			err = errors.Join(err, held.Close())
		}
		pools.Close()
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	lock := held
	if path != ":memory:" && lock == nil {
		filePath, err := filePath(ctx, pools)
		if err != nil {
			return nil, errors.Join(err, pools.Close())
		}
		if filePath != "" {
			lock, err = lockFinished(filePath)
			if err != nil {
				return nil, errors.Join(err, pools.Close())
			}
		}
	}
	s := newStore(pools, lock)
	if err := sqlstore.Migrate(ctx, pools.Write, "sqlite"); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// makeReady refuses a database with an unfinished restore, before a file is
// made where that will put one, and keeps the file private. The restore itself
// has claimed the database.
func makeReady(path string, claimed bool) error {
	if path == ":memory:" { // no file, and on Windows not even a file's name
		return nil
	}
	if !claimed && checkRestoreFinished(path) != nil {
		lock, err := lockFinished(path)
		if err != nil {
			return err
		}
		if err := lock.Close(); err != nil { // it finished just now
			return err
		}
	}
	return keepPrivate(path)
}

// lockFinished is lockDatabaseFile for a database that no restore left
// unfinished. While one is running, the error is that of the lock.
func lockFinished(path string) (*os.File, error) {
	lock, err := lockDatabaseFile(path)
	if err != nil {
		return nil, err
	}
	if err := checkRestoreFinished(path); err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

// keepPrivate makes sure other accounts of this computer can't read the
// database file: it creates a new one for the owner alone, where SQLite would
// follow the umask, and closes an older one to everybody but its owner and
// group. SQLite gives the -wal and -shm files the same mode.
func keepPrivate(path string) error {
	if path == ":memory:" || strings.HasPrefix(path, "file:") {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if mode := info.Mode().Perm(); mode&0o007 != 0 {
		// A file system without modes refuses this, and the server still runs.
		_ = f.Chmod(mode &^ 0o007)
	}
	return nil
}

// openPools opens the writer, the readers and the checkpointer of a file,
// or one connection for everything in memory (every connection to
// ":memory:" is a separate database).
func openPools(ctx context.Context, path string, wrap sqlstore.DriverWrapper, log *slog.Logger) (*sqlstore.Pools, error) {
	if path == ":memory:" {
		mem, err := openPool(path, wrap, 1, roleMemory)
		if err != nil {
			return nil, err
		}
		return sqlstore.SerialWriter(mem, mem, 1), nil
	}
	w, err := openPool(path, wrap, 1, roleWriter)
	if err != nil {
		return nil, err
	}
	// The writer runs first, so the file is in WAL mode before anyone reads.
	if err := w.PingContext(ctx); err != nil {
		return nil, errors.Join(err, w.Close())
	}
	n := readers()
	r, err := openPool(path, wrap, n, roleReader)
	if err != nil {
		return nil, errors.Join(err, w.Close())
	}
	// Keep readers through a burst so later pages need not reopen the
	// file and map it again. Release them after the burst.
	r.SetConnMaxIdleTime(5 * time.Second)
	// Upkeep, not anybody's query: the checkpointer is left out of what a
	// wrapped driver counts (queries per action, the slow-query log).
	c, err := openPool(path, nil, 1, roleCheckpointer)
	if err != nil {
		return nil, errors.Join(err, r.Close(), w.Close())
	}
	file, err := openDatabaseFile(ctx, c)
	if err != nil {
		return nil, errors.Join(err, c.Close(), r.Close(), w.Close())
	}
	pools := sqlstore.SerialWriter(w, r, n)
	cp := newCheckpointer(c, pools, log, restartOverPages)
	if file != nil {
		pools.Hold(file)
		cp.syncFile = file.Sync
	}
	cp.start(ctx, checkpointEvery)
	pools.Run(cp)
	return pools, nil
}

func readers() int { return min(max(runtime.NumCPU(), minReaders), maxReaders) }

func openPool(path string, wrap sqlstore.DriverWrapper, conns int, r role) (*sql.DB, error) {
	d, err := sqlstore.OpenDB("sqlite", dsnFor(path, r), wrap)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(conns)
	d.SetMaxIdleConns(conns)
	return d, nil
}

// role is what a connection is for; it decides its settings.
type role int

const (
	roleMemory role = iota
	roleWriter
	roleReader
	roleCheckpointer
)

func dsnFor(path string, r role) string {
	busy := busyTimeoutMs
	if r == roleCheckpointer {
		busy = 0 // it retries in Go (see checkpoint.go)
	}
	pragmas := url.Values{}
	for _, p := range []string{"busy_timeout(" + strconv.Itoa(busy) + ")", "foreign_keys(1)", "synchronous(NORMAL)"} {
		pragmas.Add("_pragma", p)
	}
	switch r {
	case roleWriter:
		pragmas.Add("_pragma", "journal_mode(WAL)")
		// The checkpointer copies the log; commits never do (see checkpoint.go).
		pragmas.Add("_pragma", "wal_autocheckpoint(0)")
		// Take the write lock when a transaction starts, so a writer in
		// another process waits instead of failing with "database is locked".
		pragmas.Set("_txlock", "immediate")
	case roleReader:
		pragmas.Add("_pragma", "query_only(1)")
		// Read file pages directly instead of taking SQLite's shared page
		// mutex on each visit. Each reader maps the same first 256 MiB;
		// leave small address spaces alone.
		if strconv.IntSize == 64 {
			pragmas.Add("_pragma", "mmap_size("+strconv.Itoa(256<<20)+")")
		}
	}
	if r == roleWriter || r == roleCheckpointer {
		pragmas.Add("_pragma", "journal_size_limit("+strconv.Itoa(walSizeLimit)+")")
	}
	if strings.HasPrefix(path, "file:") {
		return path + "&" + pragmas.Encode()
	}
	return "file:" + path + "?" + pragmas.Encode()
}
