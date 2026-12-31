package diskblob

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// PathPrefix is where Handler expects requests: {BaseURL}/blob/{sha256}.
const PathPrefix = "/blob/"

// MinSecretBytes is the shortest accepted signing secret.
const MinSecretBytes = 32

// Config says where files live and how links are signed.
type Config struct {
	// Dir holds the files, as Dir/sha256/ab/cdef... (the rest of the hash).
	Dir string
	// BaseURL is the server's external URL, e.g. "https://cadenza.example.com".
	// Links are BaseURL + PathPrefix + sha256.
	BaseURL string
	// Secret signs links with HMAC-SHA256. At least MinSecretBytes long.
	Secret []byte
	// MaxBytes is the largest upload accepted. Zero means media.MaxVideoBytes.
	MaxBytes int64
	// Clock defaults to kernel.SystemClock.
	Clock kernel.Clock
	// Log hears why a file could not be stored or read; nil for nobody.
	Log *slog.Logger
}

// Store keeps files on disk and signs links to its own Handler.
type Store struct {
	publish  sync.Mutex // final rename and proof, never the transfer
	dir      string
	baseURL  string
	secret   []byte
	maxBytes int64
	clock    kernel.Clock
	log      *slog.Logger
}

var (
	_ files.BlobStore   = (*Store)(nil)
	_ files.ProofKeeper = (*Store)(nil)
)

// New checks cfg and creates Dir if needed.
func New(cfg Config) (*Store, error) {
	if cfg.Dir == "" {
		return nil, kernel.Invalid("diskblob: folder is not set")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, kernel.Invalid("diskblob: base URL %q must start with http:// or https://", cfg.BaseURL)
	}
	if len(cfg.Secret) < MinSecretBytes {
		return nil, kernel.Invalid("diskblob: signing secret is %d bytes; it must be at least %d", len(cfg.Secret), MinSecretBytes)
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = media.MaxVideoBytes
	}
	if cfg.Clock == nil {
		cfg.Clock = kernel.SystemClock{}
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, kernel.Invalid("diskblob: folder %q: %v", cfg.Dir, err)
	}
	for _, d := range []string{dir, filepath.Join(dir, "tmp")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			e := kernel.Unavailable("diskblob: cannot create folder %s", d)
			e.Err = err
			return nil, e
		}
	}
	dropStaleTemp(filepath.Join(dir, "tmp"), cfg.Clock.Now())
	return &Store{
		dir:      dir,
		baseURL:  base,
		secret:   append([]byte(nil), cfg.Secret...),
		maxBytes: cfg.MaxBytes,
		clock:    cfg.Clock,
		log:      cfg.Log,
	}, nil
}

// staleTemp is how old an unfinished upload's temp file must be before
// start-up removes it: older than any upload still running.
const staleTemp = time.Hour

// dropStaleTemp removes the temp files uploads and health checks left when
// the server stopped mid-write. Files younger than staleTemp stay, in case
// another process on the folder is writing them; failures are ignored, as
// the next start tries again.
func dropStaleTemp(tmp string, now time.Time) {
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || (!strings.HasPrefix(name, "put-") && !strings.HasPrefix(name, "health-")) {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > staleTemp {
			_ = os.Remove(filepath.Join(tmp, name))
		}
	}
}

// Stat reports whether the file is on disk and its size.
func (s *Store) Stat(ctx context.Context, sha256 string) (int64, bool, error) {
	_, endSpan := tracework.Start(ctx, "storage.stat")
	defer endSpan()
	if !media.ValidSHA256(sha256) {
		return 0, false, kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	fi, err := os.Stat(s.path(sha256))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		e := kernel.Unavailable("diskblob: checking file failed")
		e.Err = err
		return 0, false, e
	}
	return fi.Size(), true, nil
}

// path is where a file with this hash lives. Callers must pass a valid
// SHA-256 (64 lowercase hex characters), which cannot contain separators.
func (s *Store) path(sha256 string) string {
	return filepath.Join(s.dir, "sha256", sha256[:2], sha256[2:])
}

// Delete removes the file; a file that is not there is already deleted.
func (s *Store) Delete(ctx context.Context, sha256 string) error {
	_, endSpan := tracework.Start(ctx, "storage.delete")
	defer endSpan()
	if !media.ValidSHA256(sha256) {
		return kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	err := os.Remove(s.path(sha256))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		e := kernel.Unavailable("diskblob: deleting file failed")
		e.Err = err
		return e
	}
	if err := s.removeProof(sha256); err != nil {
		e := kernel.Unavailable("diskblob: deleting upload proof failed")
		e.Err = err
		return e
	}
	return nil
}
