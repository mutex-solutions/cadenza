package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A rate limit, from the server or from a proxy in front of it, comes back
// as rate_limited with the wait it asked for.
func TestRateLimitAnswers(t *testing.T) {
	for _, c := range []struct {
		name, body, header string
		want               time.Duration
		fix                string
	}{
		{"server", `{"error":{"kind":"rate_limited","message":"too many attempts","fix":"try again in 42 s","retry_after":42}}`, "42", 42 * time.Second, "try again in 42 s"},
		{"proxy", "error code: 1015", "4", 4 * time.Second, "try again in 4 s"},
		{"proxy without a header", "slow down", "", time.Minute, "try again in 60 s"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if c.header != "" {
				w.Header().Set("Retry-After", c.header)
			}
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(c.body))
		}))
		a := &App{HTTP: srv.Client(), Version: "dev"}
		err := a.do(context.Background(), srv.URL, "version", nil, nil, "", nil, nil)
		srv.Close()
		var ke *kernel.Error
		if !errors.As(err, &ke) || ke.Kind != kernel.KindRateLimited || ke.RetryAfter != c.want || ke.Fix != c.fix {
			t.Errorf("%s: %+v", c.name, err)
		}
	}
}

// Login waits out a rate-limited poll as long as the server asks, but gives
// up after a few in a row instead of polling a limit forever.
func TestPollBackoff(t *testing.T) {
	limited := 0
	if _, ok := pollBackoff(kernel.Invalid("no"), &limited); ok {
		t.Fatal("only a rate limit is waited out")
	}
	if wait, ok := pollBackoff(kernel.RateLimited(30*time.Second), &limited); !ok || wait != 30*time.Second {
		t.Fatalf("wait %s %v", wait, ok)
	}
	if wait, _ := pollBackoff(kernel.RateLimited(0), &limited); wait != pollEvery {
		t.Fatalf("never faster than the poll: %s", wait)
	}
	for range maxLimitedPolls - 2 {
		if _, ok := pollBackoff(kernel.RateLimited(time.Second), &limited); !ok {
			t.Fatal("gave up too soon")
		}
	}
	if _, ok := pollBackoff(kernel.RateLimited(time.Second), &limited); ok {
		t.Fatal("must give up after a run of limits")
	}
	if _, ok := pollBackoff(nil, &limited); ok || limited != 0 {
		t.Fatal("an answer starts the count again")
	}
}
