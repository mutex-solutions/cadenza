package s3

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ReadBlob opens a stored object's bytes, for packing a .cadenza file.
func (s *Store) ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error) {
	if !media.ValidSHA256(sha256) {
		return nil, kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	return s.read(ctx, media.ObjectKey(sha256))
}

// ReadStaged opens the bytes put at uploadID's spare key.
func (s *Store) ReadStaged(ctx context.Context, uploadID string) (io.ReadCloser, error) {
	if !validUploadID(uploadID) {
		return nil, kernel.Invalid("s3: upload id is missing or malformed")
	}
	return s.read(ctx, stagedKey(uploadID))
}

func (s *Store) read(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		var status interface{ HTTPStatusCode() int }
		if errors.As(err, &status) && status.HTTPStatusCode() == http.StatusNotFound {
			return nil, kernel.NotFound("%s is not stored", key)
		}
		e := kernel.Unavailable("s3: reading object failed")
		e.Err = err
		return nil, e
	}
	return out.Body, nil
}

// WriteBlob stores bytes from an opened .cadenza file under their SHA-256;
// the store checks the checksum where it can, and the reader fails on a
// mismatch otherwise.
func (s *Store) WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error {
	raw, err := hex.DecodeString(sha256)
	if err != nil || !media.ValidSHA256(sha256) {
		return kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	in := &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(media.ObjectKey(sha256)), Body: r,
		ContentLength: aws.Int64(size)}
	if s.checksum == ChecksumSHA256 {
		in.ChecksumSHA256 = aws.String(base64.StdEncoding.EncodeToString(raw))
	}
	// The SDK hashes HTTP request bodies before sending them and must rewind them.
	if _, seekable := r.(io.Seeker); s.plainHTTP && !seekable {
		return s.writeStreamBlob(ctx, in, size)
	}
	return s.putBlob(ctx, in)
}

func (s *Store) putBlob(ctx context.Context, in *s3.PutObjectInput) error {
	if _, err := s.api.PutObject(ctx, in); err != nil {
		var invalid *kernel.Error
		if errors.As(err, &invalid) && invalid.Kind == kernel.KindInvalid {
			return invalid
		}
		e := kernel.Unavailable("s3: storing object failed")
		e.Err = err
		return e
	}
	return nil
}
