package infrastructure

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Blobs is where file contents live: S3, or the local disk in trial mode.
type Blobs struct {
	Store files.BlobStore
	// Check is the storage part of /healthz.
	Check interface {
		Check(ctx context.Context) error
	}
	// Handler serves the disk's signed links; nil with S3.
	Handler http.Handler
}

// NewBlobs opens S3, or the local disk when no bucket is set.
func NewBlobs(ctx context.Context, s Settings, st sqlstore.Settings, log *slog.Logger) (Blobs, error) {
	if s.S3.Bucket != "" {
		b, err := s3.New(s3.Config{Endpoint: s.S3.Endpoint, PublicEndpoint: s.S3.PublicEndpoint, Region: s.S3.Region,
			Bucket: s.S3.Bucket, AccessKey: s.S3.AccessKey, SecretKey: s.S3.SecretKey, ChecksumMode: s.S3.Checksum})
		if err != nil {
			return Blobs{}, fmt.Errorf("object storage: %w", err)
		}
		ensureBucket(ctx, b, s.S3.Bucket, log)
		if len(s.S3.CORSOrigins) > 0 {
			setCORS(ctx, b, s.S3.CORSOrigins, log)
		}
		return Blobs{Store: b, Check: b}, nil
	}
	secret, err := storedSecret(ctx, st, "blob_signing_secret")
	if err != nil {
		return Blobs{}, err
	}
	key, _ := hex.DecodeString(secret)
	d, err := diskblob.New(diskblob.Config{Dir: s.BlobDir, BaseURL: s.PublicURL, Secret: key, Log: log})
	if err != nil {
		return Blobs{}, fmt.Errorf("local file storage: %w", err)
	}
	log.Info("files are stored on this server's disk; set CADENZA_S3_BUCKET to keep them in object storage instead", "dir", s.BlobDir)
	return Blobs{Store: d, Check: d, Handler: d.Handler()}, nil
}

// ensureBucket creates the bucket when it is missing. A store that does not
// answer yet is only logged: /healthz reports it until it does.
func ensureBucket(ctx context.Context, b *s3.Store, bucket string, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	created, err := b.EnsureBucket(ctx)
	switch {
	case err != nil:
		log.Warn("could not check or create the bucket; files will fail until object storage answers", "bucket", bucket, "err", err)
	case created:
		log.Info("created the bucket", "bucket", bucket)
	}
}

// setCORS lets the web app's origins use signed links. Like ensureBucket it
// only logs a failure: uploads from browsers fail until it works.
func setCORS(ctx context.Context, b *s3.Store, origins []string, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := b.SetCORS(ctx, origins); err != nil {
		log.Warn("could not set the bucket's CORS rule; uploads from browsers will fail", "err", err)
		return
	}
	log.Info("set the bucket's CORS rule", "origins", origins)
}

// BlobStore is the file store the contexts use.
func BlobStore(b Blobs) files.BlobStore { return b.Store }
