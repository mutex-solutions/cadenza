package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// HostCopies lists what t's people made, changed and removed on other servers
// after since, which a restore of a backup from then doesn't undo there. here
// is t's own address.
func HostCopies(ctx context.Context, t Target, here string, since time.Time) ([]sqlstore.HostCopy, error) {
	engine, db := t.engine()
	if engine == "sqlite" {
		return sqlite.ReadHostCopies(ctx, db, here, since)
	}
	return postgres.ReadHostCopies(ctx, db, here, since)
}

// MadeAt is when the backup in file was started. It reads the manifest only
// and checks nothing else.
func MadeAt(file string) (time.Time, error) {
	f, err := os.Open(file)
	if err != nil {
		return time.Time{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s is not a Cadenza backup: %w", file, err)
	}
	entries := int64(0)
	for tr := tar.NewReader(gz); ; entries++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return time.Time{}, fmt.Errorf("%s has no manifest: it is not a complete Cadenza backup", file)
		}
		if err != nil {
			return time.Time{}, fmt.Errorf("read the backup: %w", err)
		}
		if h.Name != manifestPath {
			continue
		}
		var m Manifest
		if err := json.NewDecoder(io.LimitReader(tr, defaultLimits.manifest+defaultLimits.perEntry*entries)).Decode(&m); err != nil {
			return time.Time{}, fmt.Errorf("read the manifest: %w", err)
		}
		return m.CreatedAt, nil
	}
}
