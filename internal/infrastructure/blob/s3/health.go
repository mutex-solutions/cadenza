package s3

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Check reports whether the bucket answers with these credentials (a HEAD
// request), for the server's health check. Any failure is
// kernel.KindUnavailable.
func (s *Store) Check(ctx context.Context) error {
	if _, err := s.api.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)}); err != nil {
		e := kernel.Unavailable("s3: the bucket does not answer")
		e.Err = err
		return e
	}
	return nil
}
