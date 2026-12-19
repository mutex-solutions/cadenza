package turnstile_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/turnstile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// lenientCloudflare accepts every token, as siteverify can for checks close
// together, or answers with Cloudflare's own internal error.
func lenientCloudflare(t *testing.T, codes ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": len(codes) == 0, "action": "report",
			"hostname": "cadenza.example.com", "error-codes": codes})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// One token passes once however many checks of it run at once, even when
// Cloudflare accepts them all; it is remembered for five minutes.
func TestTokenPassesOnce(t *testing.T) {
	srv := lenientCloudflare(t)
	now := time.Unix(1000, 0)
	v := turnstile.New(turnstile.Config{SiteKey: "site", Secret: "secret", Hostnames: []string{"cadenza.example.com"},
		URL: srv.URL, Client: srv.Client(), Now: func() time.Time { return now }})
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v.Check(context.Background(), "same", "", "report") == nil {
				mu.Lock()
				passed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if passed != 1 {
		t.Fatalf("one token passed %d times", passed)
	}
	if err := v.Check(context.Background(), "other", "", "report"); err != nil {
		t.Fatalf("another token: %v", err)
	}
}

// Cloudflare's own internal error is its outage, not a failed check.
func TestCloudflareInternalErrorIsAnOutage(t *testing.T) {
	srv := lenientCloudflare(t, "internal-error")
	v := turnstile.New(turnstile.Config{SiteKey: "site", Secret: "secret", Hostnames: []string{"cadenza.example.com"},
		URL: srv.URL, Client: srv.Client()})
	if err := v.Check(context.Background(), "tok", "", "report"); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("internal-error: %v", err)
	}
}
