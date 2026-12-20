package s3

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// EnsureBucket creates the bucket when the store says it does not exist, so
// a fresh RustFS or SeaweedFS needs no setup step. It reports whether it
// created the bucket. A bucket that exists, or that another request created
// first, is not an error.
func (s *Store) EnsureBucket(ctx context.Context) (bool, error) {
	_, err := s.api.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)})
	if err == nil {
		return false, nil
	}
	if !isNotFound(err) {
		return false, unavailable("s3: the bucket does not answer", err)
	}
	in := &s3.CreateBucketInput{Bucket: aws.String(s.bucket)}
	// us-east-1 is the one region that must not be named in the request.
	if r := s.region; r != "" && r != "us-east-1" {
		in.CreateBucketConfiguration = &types.CreateBucketConfiguration{LocationConstraint: types.BucketLocationConstraint(r)}
	}
	if _, err := s.api.CreateBucket(ctx, in); err != nil {
		var owned *types.BucketAlreadyOwnedByYou
		if errors.As(err, &owned) {
			return false, nil
		}
		return false, unavailable("s3: could not create the bucket", err)
	}
	return true, nil
}

func isNotFound(err error) bool {
	var nf *types.NotFound
	var nb *types.NoSuchBucket
	return errors.As(err, &nf) || errors.As(err, &nb)
}

func unavailable(msg string, err error) error {
	e := kernel.Unavailable("%s", msg)
	e.Err = err
	return e
}
