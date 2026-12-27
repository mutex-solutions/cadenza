package s3

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// The SDK's own retry could be answered while the first request is still
// under way, so a file's delete is sent once. A spare key is never written
// twice, so its delete may be repeated.
func TestDeleteIsSentOnce(t *testing.T) {
	var sent atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.MaxAttempts = 3
	store := newStore(t, cfg)
	err := store.Delete(context.Background(), shaHex([]byte("a")))
	if err == nil || sent.Load() != 1 {
		t.Fatalf("sent %d deletes (%v), want one that fails", sent.Load(), err)
	}
	if err := store.DeleteStaged(context.Background(), "0123456789abcdef0123456789abcdef"); err == nil || sent.Load() < 3 {
		t.Fatalf("sent %d deletes in all (%v), want the spare key's repeated", sent.Load(), err)
	}
}
