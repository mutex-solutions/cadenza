package harness

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// slowQuery is the threshold of the slow-query log.
const slowQuery = 25 * time.Millisecond

// Env is one running server with its data set.
type Env struct {
	URL      string
	Handler  http.Handler // the server's handler, with any injected fault
	Counter  *sqlcount.Counter
	Manifest dataset.Manifest
	Startup  time.Duration
	Dataset  DatasetInfo

	publishers []dataset.FirstShare
	srv        *app.Server
	ts         *httptest.Server
	// stopSearch ends what keepSearch began and waits for it.
	stopSearch func()
}

// keepSearch starts the server's own work for search: writes leave some of
// theirs to it, so it runs here as in a real server.
func (e *Env) keepSearch(ctx context.Context) {
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	stopped := make(chan struct{})
	go func() { defer close(stopped); e.srv.KeepSearch(ctx) }()
	e.stopSearch = func() { stop(); <-stopped }
}

// restSearch ends that work with none left to do, until keepSearch: what is
// counted meanwhile is not its statements.
func (e *Env) restSearch(ctx context.Context) error {
	e.stopSearch()
	return e.srv.CatchUpSearch(ctx)
}

// DatasetInfo says what the run measured on and how it got it.
type DatasetInfo struct {
	dataset.Counts
	Engine       string  `json:"engine"`
	Cached       bool    `json:"cached"`
	BuildSeconds float64 `json:"build_seconds"`
}

// DestructiveEnv is the explicit opt-in for wiping a Postgres database.
const DestructiveEnv = "CADENZA_BENCH_ALLOW_DESTRUCTIVE"

// Engine is a database to run on.
type Engine struct {
	withPublishers bool
	Name           string // "sqlite" or "postgres"
	PostgresURL    string // for postgres: a disposable database the run may wipe
	// AllowDestructive opts this run into dropping the database's public
	// schema. Without it (and without DestructiveEnv=1) Postgres refuses.
	AllowDestructive bool
	// Warn receives the destructive warning; nil writes to os.Stderr.
	Warn io.Writer
}

// Start prepares the data set for shape on engine and starts a server on it
// in workDir. Close stops it.
func Start(ctx context.Context, eng Engine, shape dataset.Shape, cacheDir, workDir string, fault Fault) (*Env, error) {
	return startServer(ctx, eng, Options{Shape: shape, CacheDir: cacheDir, WorkDir: workDir, Fault: fault}, false)
}

func startServer(ctx context.Context, eng Engine, o Options, mcpLoad bool) (*Env, error) {
	dbURL, info, m, err := prepare(ctx, eng, o.Shape, o.CacheDir, o.WorkDir)
	if err != nil {
		return nil, err
	}
	var publishers []dataset.FirstShare
	if eng.withPublishers {
		publishers, err = preparePublishers(ctx, eng, o.WorkDir)
		if err != nil {
			return nil, fmt.Errorf("first-share fixtures: %w", err)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	url := "http://" + ln.Addr().String()
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": filepath.Join(o.WorkDir, "data"), "CADENZA_PUBLIC_URL": url,
			"CADENZA_DATABASE": dbURL}[k]
	})
	if err != nil {
		ln.Close()
		return nil, err
	}
	if mcpLoad {
		cfg.MetricsToken = benchMetrics
	} else {
		// Only the ordinary API mix makes more writes than a session may.
		cfg.AgentWritesPerMinute = -1
	}
	counter := sqlcount.New(slowQuery)
	began := time.Now()
	srv, err := app.New(ctx, cfg, "bench", slog.New(slog.NewTextHandler(io.Discard, nil)), app.WithDriverWrapper(counter.Wrap))
	if err != nil {
		ln.Close()
		return nil, fmt.Errorf("start server: %w", err)
	}
	startup := time.Since(began)
	if err := srv.CatchUpSearch(ctx); err != nil {
		return nil, errors.Join(err, srv.Close(), ln.Close())
	}
	h := o.Fault.wrap(srv.Handler())
	ts := &httptest.Server{Listener: ln, Config: &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}}
	ts.Start()
	env := &Env{publishers: publishers, URL: url, Handler: h, Counter: counter, Manifest: m, Startup: startup, Dataset: info, srv: srv, ts: ts}
	env.keepSearch(ctx)
	return env, nil
}

// Close stops the server and releases storage.
func (e *Env) Close() error {
	e.ts.Close()
	e.stopSearch()
	return e.srv.Close()
}

func prepare(ctx context.Context, eng Engine, shape dataset.Shape, cacheDir, workDir string) (string, DatasetInfo, dataset.Manifest, error) {
	if eng.Name == "postgres" {
		m, err := buildPostgres(ctx, eng, shape)
		if err == nil {
			err = freshenMachines(ctx, "pgx", eng.PostgresURL, "$1")
		}
		info := DatasetInfo{Counts: m.Counts, Engine: eng.Name, BuildSeconds: m.BuildSeconds}
		return eng.PostgresURL, info, m, err
	}
	c, err := dataset.Ensure(ctx, cacheDir, shape)
	if err != nil {
		return "", DatasetInfo{}, dataset.Manifest{}, fmt.Errorf("data set: %w", err)
	}
	path := filepath.Join(workDir, "cadenza.db")
	if err := dataset.CopyDB(c.DB, path); err != nil {
		return "", DatasetInfo{}, dataset.Manifest{}, err
	}
	if err := freshenMachines(ctx, "sqlite", path, "?"); err != nil {
		return "", DatasetInfo{}, dataset.Manifest{}, err
	}
	info := DatasetInfo{Counts: c.Manifest.Counts, Engine: eng.Name, Cached: !c.Built, BuildSeconds: c.Manifest.BuildSeconds}
	return "sqlite:" + path, info, c.Manifest, nil
}

// freshenMachines marks the data set's machines as seen now. The data set
// is generated on a fixed clock (January 2026, so cached copies stay the
// same), and a server running months later would refuse machine keys
// unused for 90 days (accessdomain.MachineIdleTTL).
func freshenMachines(ctx context.Context, driver, dsn, arg string) error {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "UPDATE machines SET last_seen_at = "+arg, time.Now().UnixMilli()); err != nil { //nolint:gosec // arg is a placeholder, "?" or "$1"
		return fmt.Errorf("freshen the data set's machines: %w", err)
	}
	return nil
}

// buildPostgres wipes the database and builds the data set in it. Postgres
// data sets are not cached: the full tier runs rarely and builds fresh.
func buildPostgres(ctx context.Context, eng Engine, shape dataset.Shape) (dataset.Manifest, error) {
	if err := checkDestructive(eng, os.Getenv); err != nil {
		return dataset.Manifest{}, err
	}
	name, err := disposableDatabase(eng.PostgresURL)
	if err != nil {
		return dataset.Manifest{}, err
	}
	warn := eng.Warn
	if warn == nil {
		warn = os.Stderr
	}
	fmt.Fprint(warn, destructiveWarning(name))
	db, err := sql.Open("pgx", eng.PostgresURL)
	if err != nil {
		return dataset.Manifest{}, err
	}
	_, err = db.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	db.Close()
	if err != nil {
		return dataset.Manifest{}, fmt.Errorf("reset postgres: %w", err)
	}
	st, err := postgres.Open(ctx, eng.PostgresURL)
	if err != nil {
		return dataset.Manifest{}, err
	}
	m, err := dataset.Build(ctx, st, shape)
	st.Close()
	if err != nil {
		return m, err
	}
	db, err = sql.Open("pgx", eng.PostgresURL)
	if err != nil {
		return m, err
	}
	defer db.Close()
	return m, settlePostgres(ctx, db)
}

// settlePostgres finishes the bulk load's upkeep before anything is timed:
// it vacuums and analyzes every table and writes the dirty pages out, so
// autovacuum and the checkpoint of the build do not share the disk with the
// measurements (the SQLite copy arrives checkpointed already).
func settlePostgres(ctx context.Context, db execer) error {
	for _, q := range []string{"VACUUM (ANALYZE)", "CHECKPOINT"} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("settle postgres after the build (%s): %w", q, err)
		}
	}
	return nil
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func destructiveWarning(name string) string {
	return fmt.Sprintf("WARNING: destructive benchmark setup: dropping the entire public schema of postgres database %q. Every table and row in it will be deleted; use only a disposable database.\n", name)
}

// checkDestructive requires the explicit destructive opt-in and a URL.
func checkDestructive(eng Engine, getenv func(string) string) error {
	if eng.PostgresURL == "" {
		return fmt.Errorf("postgres needs CADENZA_TEST_POSTGRES: a disposable database the benchmark may wipe")
	}
	if eng.AllowDestructive || getenv(DestructiveEnv) == "1" {
		return nil
	}
	return fmt.Errorf("refusing to wipe a postgres database without an explicit opt-in: benchmarks drop and recreate its entire public schema; use a disposable database and pass -destructive-db or set %s=1", DestructiveEnv)
}

// disposableDatabase checks that raw names a database, and not one of
// Postgres's own system databases, and returns its name. It accepts URLs
// and keyword DSNs through the driver's own parser.
func disposableDatabase(raw string) (string, error) {
	cfg, err := pgconn.ParseConfig(raw)
	if err != nil {
		return "", fmt.Errorf("postgres connection string is not valid: %w", err)
	}
	name := cfg.Database
	switch name {
	case "":
		return "", fmt.Errorf("postgres connection string must name a disposable database")
	case "postgres", "template0", "template1":
		return "", fmt.Errorf("refusing to wipe postgres system database %q: use a disposable database", name)
	}
	return name, nil
}

// Seven accounts have room for the profile (13 calls) and timing (105)
// even when each starts at the first account. None exceeds 20 checks.
func preparePublishers(ctx context.Context, eng Engine, workDir string) ([]dataset.FirstShare, error) {
	var st interface {
		dataset.Store
		Close() error
	}
	var err error
	if eng.Name == "postgres" {
		st, err = postgres.Open(ctx, eng.PostgresURL)
	} else {
		st, err = sqlite.Open(ctx, filepath.Join(workDir, "cadenza.db"))
	}
	if err != nil {
		return nil, err
	}
	publishers, err := dataset.FirstShares(ctx, st, 7)
	return publishers, errors.Join(err, st.Close())
}
