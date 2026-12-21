package updates

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
)

// ErrNotFound is returned by a Store for a key it does not hold.
var ErrNotFound = errors.New("updates: object not found")

// Object is a stored object being read. The caller closes Body.
type Object struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64 // -1 when unknown
}

// Store is the bucket the service reads and the publisher writes.
type Store interface {
	Get(ctx context.Context, key string) (Object, error)
	Put(ctx context.Context, key string, body []byte, contentType string) error
	Exists(ctx context.Context, key string) (bool, error)
}

// The platforms the protocol knows.
const (
	PlatformIOS     = "ios"
	PlatformAndroid = "android"
)

var (
	runtimePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	assetKeyPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	updateIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// checkTarget rejects a runtime version or platform that cannot be part of
// a bucket key, so a request can never name a key outside the layout.
func checkTarget(runtime, platform string) error {
	if !runtimePattern.MatchString(runtime) {
		return fmt.Errorf("runtime version %q must be letters, digits, '.', '_' or '-' (at most 64)", runtime)
	}
	if platform != PlatformIOS && platform != PlatformAndroid {
		return fmt.Errorf("platform %q must be %q or %q", platform, PlatformIOS, PlatformAndroid)
	}
	return nil
}

func assetKey(sha256Hex string) string { return "assets/" + sha256Hex }

func updateKey(runtime, platform, id string) string {
	return "updates/" + runtime + "/" + platform + "/" + id + ".json"
}

func pointerKey(runtime, platform string) string {
	return "pointers/" + runtime + "/" + platform + ".json"
}

func readAll(ctx context.Context, s Store, key string) ([]byte, error) {
	obj, err := s.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer obj.Body.Close()
	return io.ReadAll(io.LimitReader(obj.Body, maxDocumentSize))
}

// maxDocumentSize caps a manifest or pointer read from the bucket.
const maxDocumentSize = 4 << 20
