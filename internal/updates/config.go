package updates

import (
	"errors"
	"net/url"
	"strings"
)

// BucketConfig is how to reach the bucket, from CADENZA_UPDATES_S3_*.
type BucketConfig struct {
	Endpoint, Region, Bucket, AccessKey, SecretKey string
}

// Config is the service's settings, from the environment.
type Config struct {
	Addr      string // CADENZA_UPDATES_ADDR, default :8080
	PublicURL string // CADENZA_UPDATES_PUBLIC_URL, e.g. https://updates.mutex.solutions
	Bucket    BucketConfig
}

// LoadConfig reads the CADENZA_UPDATES_* variables.
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		Addr:      getenv("CADENZA_UPDATES_ADDR"),
		PublicURL: strings.TrimRight(getenv("CADENZA_UPDATES_PUBLIC_URL"), "/"),
		Bucket: BucketConfig{
			Endpoint:  getenv("CADENZA_UPDATES_S3_ENDPOINT"),
			Region:    getenv("CADENZA_UPDATES_S3_REGION"),
			Bucket:    getenv("CADENZA_UPDATES_S3_BUCKET"),
			AccessKey: getenv("CADENZA_UPDATES_S3_ACCESS_KEY"),
			SecretKey: getenv("CADENZA_UPDATES_S3_SECRET_KEY"),
		},
	}
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	if c.Bucket.Region == "" {
		c.Bucket.Region = "auto"
	}
	if c.Bucket.Bucket == "" || c.Bucket.AccessKey == "" || c.Bucket.SecretKey == "" {
		return Config{}, errors.New("set CADENZA_UPDATES_S3_BUCKET, CADENZA_UPDATES_S3_ACCESS_KEY and CADENZA_UPDATES_S3_SECRET_KEY " +
			"(and CADENZA_UPDATES_S3_ENDPOINT for R2)")
	}
	return c, nil
}

// checkPublicURL is needed only to publish: asset URLs are built from it.
func (c Config) checkPublicURL() error { return checkAssetBase(c.PublicURL) }

// checkAssetBase refuses an asset base URL that is not https: the app
// fetches update code from it.
func checkAssetBase(base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("set CADENZA_UPDATES_PUBLIC_URL to the service's https address, e.g. https://updates.mutex.solutions")
	}
	return nil
}
