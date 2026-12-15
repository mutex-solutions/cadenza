package s3

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Delete removes the object. S3 answers success for a missing key too.
func (s *Store) Delete(ctx context.Context, sha256 string) error {
	if !media.ValidSHA256(sha256) {
		return kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	_, err := s.api.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(media.ObjectKey(sha256))})
	if err != nil {
		e := kernel.Unavailable("s3: deleting object failed")
		e.Err = err
		return e
	}
	return nil
}
