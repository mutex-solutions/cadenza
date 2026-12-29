package s3

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Checksum modes for Config.ChecksumMode.
const (
	// ChecksumSHA256 signs x-amz-checksum-sha256 into every upload, so the
	// store itself rejects bytes that do not match the file's SHA-256.
	ChecksumSHA256 = "sha256"
	// ChecksumNone signs no checksum header. Use it only for stores that
	// reject checksum headers (Backblaze B2). The store then accepts any
	// bytes under the key; the server checks size and hash before storing them.
	ChecksumNone = "none"
)

// Config says how to reach the store.
type Config struct {
	// Endpoint is the store's base URL as the server reaches it, e.g.
	// "http://minio:9000". Empty means AWS S3 for Region.
	Endpoint string
	// PublicEndpoint, when set, is the base URL put into signed links, for
	// when phones and agents reach the store on a different host than the
	// server does. The store must see this host, because it is signed.
	PublicEndpoint string
	Region         string // e.g. "us-east-1"; "auto" for R2
	Bucket         string
	AccessKey      string
	SecretKey      string
	// UsePathStyle puts the bucket in the path (host/bucket/key) instead of
	// the host name. Nil means true when Endpoint is set and false for AWS.
	UsePathStyle *bool
	// ChecksumMode is ChecksumSHA256 (the default when empty) or ChecksumNone.
	ChecksumMode string
	// HTTPClient is used for Stat. Nil means http.DefaultClient.
	HTTPClient *http.Client
	// MaxAttempts is how many times Stat tries a failing request. Zero means 3.
	MaxAttempts int
}

// Store signs uploads and downloads for one bucket.
type Store struct {
	bucket       string
	region       string
	checksum     string
	plainHTTP    bool
	api          *s3.Client        // reaches Endpoint, used for Stat
	presign      *s3.PresignClient // signs links for PublicEndpoint (or Endpoint)
	spoolTimeout func(int64) time.Duration
}

var (
	_ files.BlobStore      = (*Store)(nil)
	_ files.UncheckedStore = (*Store)(nil)
	_ files.LateDeleter    = (*Store)(nil)
)

// New checks cfg and builds a Store. It does not contact the store.
func New(cfg Config) (*Store, error) {
	if cfg.Bucket == "" {
		return nil, kernel.Invalid("s3: bucket is not set")
	}
	if cfg.Region == "" {
		return nil, kernel.Invalid("s3: region is not set").WithFix(`set the region, e.g. "us-east-1" or "auto" for R2`)
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, kernel.Invalid("s3: access key and secret key are required")
	}
	switch cfg.ChecksumMode {
	case "":
		cfg.ChecksumMode = ChecksumSHA256
	case ChecksumSHA256, ChecksumNone:
	default:
		return nil, kernel.Invalid("s3: checksum mode %q is unknown", cfg.ChecksumMode).
			WithFix("use %q or %q", ChecksumSHA256, ChecksumNone)
	}
	// Somebody may have put the keys in an address, so it is not repeated.
	for _, e := range [][2]string{{"endpoint", cfg.Endpoint}, {"public endpoint", cfg.PublicEndpoint}} {
		if e[1] != "" && !strings.HasPrefix(e[1], "http://") && !strings.HasPrefix(e[1], "https://") {
			return nil, kernel.Invalid("s3: the %s must start with http:// or https://", e[0])
		}
		if _, err := url.Parse(e[1]); err != nil {
			return nil, kernel.Invalid("s3: the %s is not a valid URL", e[0])
		}
	}
	pathStyle := cfg.Endpoint != ""
	if cfg.UsePathStyle != nil {
		pathStyle = *cfg.UsePathStyle
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 3
	}
	public := cfg.PublicEndpoint
	if public == "" {
		public = cfg.Endpoint
	}
	return &Store{
		bucket:       cfg.Bucket,
		region:       cfg.Region,
		checksum:     cfg.ChecksumMode,
		plainHTTP:    strings.HasPrefix(cfg.Endpoint, "http://"),
		api:          newClient(cfg, cfg.Endpoint, pathStyle),
		presign:      s3.NewPresignClient(newClient(cfg, public, pathStyle)),
		spoolTimeout: stagedUploadTimeout,
	}, nil
}

// AWSOrigin is the origin of signed links to the bucket when no endpoint is
// set, so the bucket is on AWS: its own host, or the region's for a bucket
// whose name can't be one.
func AWSOrigin(region, bucket string) (string, error) {
	e, err := s3.NewDefaultEndpointResolverV2().ResolveEndpoint(context.Background(),
		s3.EndpointParameters{Region: aws.String(region), Bucket: aws.String(bucket)})
	if err != nil {
		return "", err
	}
	return e.URI.Scheme + "://" + e.URI.Host, nil
}

func newClient(cfg Config, endpoint string, pathStyle bool) *s3.Client {
	opts := s3.Options{
		Region:       cfg.Region,
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		UsePathStyle: pathStyle,
		// Only add checksums the caller asked for. Otherwise the SDK adds
		// x-amz-sdk-checksum-algorithm to signed links, which many
		// S3-compatible stores reject.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		RetryMaxAttempts:           cfg.MaxAttempts,
	}
	if endpoint != "" {
		opts.BaseEndpoint = aws.String(endpoint)
	}
	if cfg.HTTPClient != nil {
		opts.HTTPClient = cfg.HTTPClient
	}
	return s3.New(opts)
}
