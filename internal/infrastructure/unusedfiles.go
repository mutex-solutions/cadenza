package infrastructure

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// UnusedFiles reports the stored files nothing uses, from the configured
// database and file storage. It opens both for reading only and takes no
// writer claim, so it runs beside a serving server and changes nothing.
func UnusedFiles(ctx context.Context, s Settings, now time.Time) (files.LeftoverReport, error) {
	var storage files.Lister = diskblob.Folder(s.BlobDir)
	if s.S3.Bucket != "" {
		b, err := s3.New(s3.Config{Endpoint: s.S3.Endpoint, Region: s.S3.Region, Bucket: s.S3.Bucket,
			AccessKey: s.S3.AccessKey, SecretKey: s.S3.SecretKey, ChecksumMode: s.S3.Checksum})
		if err != nil {
			return files.LeftoverReport{}, fmt.Errorf("object storage: %w", err)
		}
		storage = b
	}
	read := func(ctx context.Context, also []string) (files.Traces, error) {
		return postgres.ReadFileTraces(ctx, s.Database, also)
	}
	if path, ok := strings.CutPrefix(s.Database, "sqlite:"); ok {
		read = func(ctx context.Context, also []string) (files.Traces, error) {
			return sqlite.ReadFileTraces(ctx, path, also)
		}
	}
	return files.Leftovers(ctx, storage, read, now)
}
