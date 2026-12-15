// Package harness runs Cadenza's real server in this process behind a real
// HTTP listener and measures it: latency per action under concurrent agents
// and readers, queries, CPU and memory per action, load capacity, overload
// and recovery, and a soak for leaks (ADR-0018).
package harness

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/server"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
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

	srv *server.Server
	ts  *httptest.Server
}

// DatasetInfo says what the run measured on and how it got it.
type DatasetInfo struct {
	dataset.Counts
	Engine       string  `json:"engine"`
	Cached       bool    `json:"cached"`
	BuildSeconds float64 `json:"build_seconds"`
}

// Engine is a database to run on.
type Engine struct {
	Name        string // "sqlite" or "postgres"
	PostgresURL string // for postgres: a database the run may wipe
}

// Start prepares the data set for shape on engine and starts a server on it
// in workDir. Close stops it.
func Start(ctx context.Context, eng Engine, shape dataset.Shape, cacheDir, workDir string, fault Fault) (*Env, error) {
	dbURL, info, m, err := prepare(ctx, eng, shape, cacheDir, workDir)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	url := "http://" + ln.Addr().String()
	cfg, err := server.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": filepath.Join(workDir, "data"), "CADENZA_PUBLIC_URL": url,
			"CADENZA_DATABASE": dbURL}[k]
	})
	if err != nil {
		ln.Close()
		return nil, err
	}
	counter := sqlcount.New(slowQuery)
	began := time.Now()
	srv, err := server.New(ctx, cfg, "bench", slog.New(slog.NewTextHandler(io.Discard, nil)), server.WithDriverWrapper(counter.Wrap))
	if err != nil {
		ln.Close()
		return nil, fmt.Errorf("start server: %w", err)
	}
	startup := time.Since(began)
	h := fault.wrap(srv.Handler())
	ts := &httptest.Server{Listener: ln, Config: &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}}
	ts.Start()
	return &Env{URL: url, Handler: h, Counter: counter, Manifest: m, Startup: startup, Dataset: info, srv: srv, ts: ts}, nil
}

// Close stops the server and releases storage.
func (e *Env) Close() error {
	e.ts.Close()
	return e.srv.Close()
}

// prepare returns the database URL to serve and the data set in it.
func prepare(ctx context.Context, eng Engine, shape dataset.Shape, cacheDir, workDir string) (string, DatasetInfo, dataset.Manifest, error) {
	if eng.Name == "postgres" {
		m, err := buildPostgres(ctx, eng.PostgresURL, shape)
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
	info := DatasetInfo{Counts: c.Manifest.Counts, Engine: eng.Name, Cached: !c.Built, BuildSeconds: c.Manifest.BuildSeconds}
	return "sqlite:" + path, info, c.Manifest, nil
}

// buildPostgres wipes the database and builds the data set in it. Postgres
// data sets are not cached: the full tier runs rarely and builds fresh.
func buildPostgres(ctx context.Context, url string, shape dataset.Shape) (dataset.Manifest, error) {
	if url == "" {
		return dataset.Manifest{}, fmt.Errorf("postgres needs CADENZA_TEST_POSTGRES: a database the benchmark may wipe")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		return dataset.Manifest{}, err
	}
	_, err = db.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	db.Close()
	if err != nil {
		return dataset.Manifest{}, fmt.Errorf("reset postgres: %w", err)
	}
	st, err := postgres.Open(ctx, url)
	if err != nil {
		return dataset.Manifest{}, err
	}
	defer st.Close()
	return dataset.Build(ctx, st, shape)
}
