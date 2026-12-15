package s3

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Open reads a stored object's bytes (account export), the one time file
// bytes pass through the server.
func (s *Store) Open(ctx context.Context, sha string) (io.ReadCloser, error) {
	if !media.ValidSHA256(sha) {
		return nil, kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha)
	}
	out, err := s.api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(media.ObjectKey(sha))})
	if err != nil {
		var status interface{ HTTPStatusCode() int }
		if errors.As(err, &status) && status.HTTPStatusCode() == http.StatusNotFound {
			return nil, kernel.NotFound("file %s is not stored", sha)
		}
		e := kernel.Unavailable("s3: reading object failed")
		e.Err = err
		return nil, e
	}
	return out.Body, nil
}

// Put stores bytes that must hash to sha and be size long (account import).
// They are checked here first, so even a store without checksums gets only
// matching bytes; the copy in a temporary file lets the SDK sign the body.
func (s *Store) Put(ctx context.Context, sha string, size int64, r io.Reader) error {
	if !media.ValidSHA256(sha) {
		return kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha)
	}
	tmp, err := os.CreateTemp("", "cadenza-import-*")
	if err != nil {
		return kernel.Internal(err, "s3: temporary file")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, size+1))
	if err != nil {
		return kernel.Invalid("file %s: reading failed", sha)
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != sha {
		return kernel.Invalid("file %s does not match its size or SHA-256", sha)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return kernel.Internal(err, "s3: temporary file")
	}
	in := &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(media.ObjectKey(sha)), Body: tmp,
		ContentLength: aws.Int64(size)}
	if s.checksum == ChecksumSHA256 {
		in.ChecksumSHA256 = aws.String(checksumHeader(sha))
	}
	if _, err := s.api.PutObject(ctx, in); err != nil {
		e := kernel.Unavailable("s3: storing object failed")
		e.Err = err
		return e
	}
	return nil
}
