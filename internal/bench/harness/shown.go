// A library to look at: a server that stays up for a browser to measure.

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
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// StartShown is Start for a browser: about a third of the library is the
// owner's own notes, pictures and web pages, every file has bytes to show, and
// the newest artifact is from now, not from the data set's fixed clock. A
// workDir that has such a library already is used as it is (SQLite only).
func StartShown(ctx context.Context, eng Engine, artifacts int, cacheDir, workDir string) (*Env, error) {
	dataDir, ready := filepath.Join(workDir, "data"), filepath.Join(workDir, "ready")
	if _, err := os.Stat(ready); err == nil && eng.Name == "sqlite" {
		return serveShown(ctx, "sqlite:"+filepath.Join(workDir, "cadenza.db"), dataDir, dataset.Manifest{}, DatasetInfo{})
	}
	own := artifacts * 3 / 10
	shape := dataset.Standard().Scaled(artifacts * 65 / 100)
	dbURL, info, m, err := prepare(ctx, eng, shape, cacheDir, workDir)
	if err != nil {
		return nil, err
	}
	driver, dsn := "sqlite", strings.TrimPrefix(dbURL, "sqlite:")
	if eng.Name == "postgres" {
		driver, dsn = "pgx", dbURL
	}
	if err := addOwn(ctx, eng, dsn, driver, own, filepath.Join(dataDir, "blobs", "sha256")); err != nil {
		return nil, err
	}
	if err := os.WriteFile(ready, nil, 0o600); err != nil {
		return nil, err
	}
	return serveShown(ctx, dbURL, dataDir, m, info)
}

func addOwn(ctx context.Context, eng Engine, dsn, driver string, own int, blobs string) error {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	var first, last int64
	if err := db.QueryRowContext(ctx, "SELECT MIN(created_at), MAX(updated_at) FROM threads").Scan(&first, &last); err != nil {
		return err
	}
	var st interface {
		dataset.Store
		Close() error
	}
	if eng.Name == "postgres" {
		st, err = postgres.Open(ctx, dsn)
	} else {
		st, err = sqlite.Open(ctx, dsn)
	}
	if err != nil {
		return err
	}
	stored, err := dataset.OwnWork(ctx, st, own, time.Duration(last-first)*time.Millisecond)
	if err = errors.Join(err, st.Close()); err != nil {
		return err
	}
	for sha, data := range stored {
		if err := storeBytes(blobs, sha, data); err != nil {
			return err
		}
	}
	if err := fillFiles(ctx, db, blobs); err != nil {
		return err
	}
	return moveToNow(ctx, db, driver, time.Now().UnixMilli()-last)
}

func storeBytes(blobs, sha string, data []byte) error {
	dir := filepath.Join(blobs, sha[:2])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, sha[2:]), data, 0o600)
}

// fillFiles gives the generated files, which have no bytes, some of their type.
func fillFiles(ctx context.Context, db *sql.DB, blobs string) error {
	rows, err := db.QueryContext(ctx, "SELECT sha256, type FROM files")
	if err != nil {
		return err
	}
	defer rows.Close()
	for i := 0; rows.Next(); i++ {
		var sha, typ string
		if err := rows.Scan(&sha, &typ); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(blobs, sha[:2], sha[2:])); err == nil {
			continue
		}
		data := []byte("<!doctype html><h1>A made-up file</h1>")
		if typ == media.TypePNG || typ == media.TypeWebP {
			if data, err = dataset.Picture(i); err != nil {
				return err
			}
		}
		if err := storeBytes(blobs, sha, data); err != nil {
			return err
		}
	}
	return rows.Err()
}

// moveToNow moves every moment in the library by the same time. The database
// itself keeps copy_heads as copies say.
func moveToNow(ctx context.Context, db *sql.DB, driver string, by int64) error {
	list := "SELECT m.name, c.name FROM sqlite_master m JOIN pragma_table_info(m.name) c WHERE m.type = 'table' AND m.name <> 'copy_heads' AND c.type = 'BIGINT' AND c.name LIKE '%\\_at' ESCAPE '\\'"
	if driver == "pgx" {
		list = "SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'copy_heads' AND data_type = 'bigint' AND column_name LIKE '%\\_at'"
	}
	rows, err := db.QueryContext(ctx, list)
	if err != nil {
		return err
	}
	var moves []string
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return errors.Join(err, rows.Close())
		}
		moves = append(moves, fmt.Sprintf("UPDATE %q SET %q = %q + %d WHERE %q > 0", table, column, column, by, column))
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, q := range moves {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

func serveShown(ctx context.Context, dbURL, dataDir string, m dataset.Manifest, info DatasetInfo) (*Env, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	url := "http://" + ln.Addr().String()
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": dataDir, "CADENZA_PUBLIC_URL": url, "CADENZA_DATABASE": dbURL}[k]
	})
	if err != nil {
		return nil, errors.Join(err, ln.Close())
	}
	counter := sqlcount.New(slowQuery)
	srv, err := app.New(ctx, cfg, "bench", slog.New(slog.NewTextHandler(io.Discard, nil)), app.WithDriverWrapper(counter.Wrap))
	if err != nil {
		return nil, errors.Join(err, ln.Close())
	}
	if err := srv.CatchUpSearch(ctx); err != nil {
		return nil, errors.Join(err, srv.Close(), ln.Close())
	}
	mux := http.NewServeMux()
	mux.Handle("/", srv.Handler())
	ts := &httptest.Server{Listener: ln, Config: &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}}
	ts.Start()
	env := &Env{URL: url, Handler: mux, Counter: counter, Manifest: m, Dataset: info, srv: srv, ts: ts}
	env.keepSearch(ctx)
	return env, nil
}
