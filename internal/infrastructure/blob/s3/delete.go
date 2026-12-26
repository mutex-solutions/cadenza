package s3

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// Bound HEAD and DELETE so an unresponsive store cannot hold import or cleanup indefinitely.
const objectRequestTimeout = 30 * time.Second

// Delete removes the object. S3 answers success for a missing key too.
func (s *Store) Delete(ctx context.Context, sha256 string) error {
	if !media.ValidSHA256(sha256) {
		return kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	return s.delete(ctx, media.ObjectKey(sha256))
}

// DeleteStaged removes uploadID's spare key.
func (s *Store) DeleteStaged(ctx context.Context, uploadID string) error {
	if !validUploadID(uploadID) {
		return kernel.Invalid("s3: upload id is missing or malformed")
	}
	return s.delete(ctx, stagedKey(uploadID))
}

func (s *Store) delete(ctx context.Context, key string) error {
	ctx, endSpan := tracework.Start(ctx, "storage.delete")
	defer endSpan()
	ctx, cancel := context.WithTimeout(ctx, objectRequestTimeout)
	defer cancel()
	_, err := s.api.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		e := kernel.Unavailable("s3: deleting object failed")
		e.Err = err
		return e
	}
	return nil
}
