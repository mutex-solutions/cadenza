package oidc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The log says how the provider refused, without the provider's own words.
func TestTheLogHasNoWordsOfTheProvider(t *testing.T) {
	for name, c := range map[string]struct {
		path, body, want string
		status           int
	}{
		"discovery":       {"/.well-known/openid-configuration", "made-up words", "503 …", 503},
		"unreadable":      {"/.well-known/openid-configuration", "made-up words", "failed to decode …", 200},
		"code":            {"/token", `{"error":"invalid_grant","error_description":"made-up words"}`, `oauth2: "invalid_grant"…`, 400},
		"words as a code": {"/token", `{"error":"made-up words"}`, "oauth2: …", 400},
		"no code":         {"/token", "made-up words", "cannot fetch token: 502 …", 502},
		"keys":            {"/jwks", "made-up words", "get keys failed: 500 …", 500},
	} {
		t.Run(name, func(t *testing.T) {
			f, s, conf := setup(t)
			front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != c.path {
					f.srv.Config.Handler.ServeHTTP(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			t.Cleanup(front.Close)
			f.as, conf.Issuer = front.URL, front.URL
			f.next(f.sign("k1", f.claims(testNow), nil))
			_, err := exchange(t, s, conf)
			if err == nil {
				t.Fatal("it worked")
			}
			if got := kernel.LogText(err); strings.Contains(got, "made-up") || !strings.Contains(got, c.want) {
				t.Errorf("the log says %q, want %q", got, c.want)
			}
		})
	}
}
