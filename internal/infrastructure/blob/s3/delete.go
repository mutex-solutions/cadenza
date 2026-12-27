package s3

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// Bound HEAD and DELETE so an unresponsive store cannot hold import or cleanup indefinitely.
const objectRequestTimeout = 30 * time.Second

// lateDelete is how long after a delete S3 may still carry it out. S3 refuses
// a request signed more than 15 minutes before or after its own time, so with
// a clock that runs ahead it is twice that.
const lateDelete = 30 * time.Minute

// DeleteMayLand is how long a delete that failed with err may still be carried
// out: not at all when the store refused it.
func (s *Store) DeleteMayLand(err error) time.Duration {
	var status interface{ HTTPStatusCode() int }
	if errors.As(err, &status) && status.HTTPStatusCode()/100 == 4 {
		return 0
	}
	return lateDelete
}

// Delete removes the object. S3 answers success for a missing key too. It is
// sent once: after a repeat that is answered, the first could still take the
// bytes of a new upload.
func (s *Store) Delete(ctx context.Context, sha256 string) error {
	if !media.ValidSHA256(sha256) {
		return kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	return s.delete(ctx, media.ObjectKey(sha256), func(o *s3.Options) { o.RetryMaxAttempts = 1 })
}

// DeleteStaged removes uploadID's spare key.
func (s *Store) DeleteStaged(ctx context.Context, uploadID string) error {
	if !validUploadID(uploadID) {
		return kernel.Invalid("s3: upload id is missing or malformed")
	}
	return s.delete(ctx, stagedKey(uploadID))
}

func (s *Store) delete(ctx context.Context, key string, opts ...func(*s3.Options)) error {
	ctx, endSpan := tracework.Start(ctx, "storage.delete")
	defer endSpan()
	ctx, cancel := context.WithTimeout(ctx, objectRequestTimeout)
	defer cancel()
	_, err := s.api.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}, opts...)
	if err != nil {
		e := kernel.Unavailable("s3: deleting object failed")
		e.Err = err
		return e
	}
	return nil
}
