package dataset

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// File names inside one cached data set.
const (
	dbFile       = "cadenza.db"
	manifestFile = "manifest.json"
)

// CacheDir is where built data sets are kept: $CADENZA_BENCH_CACHE, or
// ~/.cache/cadenza-build/bench (CI caches that folder between runs).
func CacheDir(getenv func(string) string) (string, error) {
	if d := getenv("CADENZA_BENCH_CACHE"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home folder for the benchmark cache: %w", err)
	}
	return filepath.Join(home, ".cache", "cadenza-build", "bench"), nil
}

// Key names a cached data set: it changes with the schema, the generator and
// the shape, so a stale database is never reused.
func Key(shape Shape) (string, error) {
	digest, err := sqlstore.SchemaDigest()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("schema-%s-gen%d-n%d-m%d-s%d-seed%d", digest, GeneratorVersion, shape.Artifacts, shape.Machines,
		shape.SessionsPerMachine, shape.Seed), nil
}

// Cached is a built SQLite data set on disk.
type Cached struct {
	DB       string // path of the database file; copy it before writing
	Manifest Manifest
	Built    bool // false when it came from the cache
}

// Ensure returns the cached data set for shape under dir, building it first
// when it is missing.
func Ensure(ctx context.Context, dir string, shape Shape) (Cached, error) {
	key, err := Key(shape)
	if err != nil {
		return Cached{}, err
	}
	final := filepath.Join(dir, key)
	if m, err := readManifest(final); err == nil {
		return Cached{DB: filepath.Join(final, dbFile), Manifest: m}, markUsed(final, time.Now())
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Cached{}, err
	}
	tmp, err := os.MkdirTemp(dir, ".building-")
	if err != nil {
		return Cached{}, err
	}
	defer os.RemoveAll(tmp)
	m, err := buildSQLite(ctx, filepath.Join(tmp, dbFile), shape)
	if err != nil {
		return Cached{}, err
	}
	if err := writeManifest(tmp, m); err != nil {
		return Cached{}, err
	}
	if err := os.Rename(tmp, final); err != nil {
		// Another process finished the same build first; use theirs.
		if m2, err2 := readManifest(final); err2 == nil {
			return Cached{DB: filepath.Join(final, dbFile), Manifest: m2}, nil
		}
		return Cached{}, err
	}
	return Cached{DB: filepath.Join(final, dbFile), Manifest: m, Built: true}, markUsed(final, time.Now())
}

func buildSQLite(ctx context.Context, path string, shape Shape) (Manifest, error) {
	st, err := sqlite.Open(ctx, path)
	if err != nil {
		return Manifest{}, err
	}
	m, err := Build(ctx, st, shape)
	// Closing checkpoints the write-ahead log into the one database file.
	if cerr := st.Close(); err == nil {
		err = cerr
	}
	return m, err
}

func readManifest(dir string) (Manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, err
	}
	if _, err := os.Stat(filepath.Join(dir, dbFile)); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func writeManifest(dir string, m Manifest) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, manifestFile), b, 0o600)
}

// CopyDB copies a cached database to dst, so a run can write to it without
// touching the cache.
func CopyDB(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = io.Copy(out, in)
	return err
}
