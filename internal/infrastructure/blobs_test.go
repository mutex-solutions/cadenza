package infrastructure

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// corsRecorder is an S3 store that has the bucket and keeps the last CORS
// rule it was given.
type corsRecorder struct {
	mu   sync.Mutex
	rule string
}

func (c *corsRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Method == http.MethodPut && r.URL.Query().Has("cors") {
		b, _ := io.ReadAll(r.Body)
		c.rule = string(b)
	}
	w.WriteHeader(http.StatusOK)
}

func TestNewBlobsSetsTheBucketsCORSRuleOnlyWhenAsked(t *testing.T) {
	for _, origins := range [][]string{nil, {"http://192.168.1.5:24680"}} {
		rec := &corsRecorder{}
		srv := httptest.NewServer(rec)
		s := Settings{S3: S3Settings{Endpoint: srv.URL, Region: "us-east-1", Bucket: "cadenza",
			AccessKey: "k", SecretKey: "s", CORSOrigins: origins}}
		if _, err := NewBlobs(context.Background(), s, nil, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if origins == nil && rec.rule != "" {
			t.Errorf("no origins must leave the bucket's rules alone, got %s", rec.rule)
		}
		if origins != nil && !strings.Contains(rec.rule, "<AllowedOrigin>http://192.168.1.5:24680</AllowedOrigin>") {
			t.Errorf("rule = %q", rec.rule)
		}
	}
}
