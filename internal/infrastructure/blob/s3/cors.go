package s3

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// corsMaxAge is how long, in seconds, a browser may reuse the store's
// preflight answer.
const corsMaxAge = 3600

// SetCORS replaces the bucket's CORS rules with one that lets these browser
// origins use signed links: GET, PUT and HEAD with any header, ETag exposed.
// Browsers upload and download straight from the store, so without it a
// fresh RustFS or MinIO refuses every web upload.
func (s *Store) SetCORS(ctx context.Context, origins []string) error {
	if len(origins) == 0 {
		return kernel.Invalid("s3: no origins for the CORS rule")
	}
	_, err := s.api.PutBucketCors(ctx, &s3.PutBucketCorsInput{
		Bucket: aws.String(s.bucket),
		CORSConfiguration: &types.CORSConfiguration{CORSRules: []types.CORSRule{{
			AllowedOrigins: origins,
			AllowedMethods: []string{"GET", "PUT", "HEAD"},
			AllowedHeaders: []string{"*"},
			ExposeHeaders:  []string{"ETag"},
			MaxAgeSeconds:  aws.Int32(corsMaxAge),
		}}},
	})
	if err != nil {
		return unavailable("s3: could not set the bucket's CORS rule", err)
	}
	return nil
}
