package turnstile_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/turnstile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// fakeCloudflare answers siteverify: a token is good once, for the action
// and host it was made for.
func fakeCloudflare(t *testing.T, status int) (*httptest.Server, *[]map[string]string) {
	t.Helper()
	var seen []map[string]string
	used := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		seen = append(seen, map[string]string{"secret": r.PostForm.Get("secret"), "response": r.PostForm.Get("response"),
			"remoteip": r.PostForm.Get("remoteip")})
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		tok := r.PostForm.Get("response")
		ok := !used[tok] && r.PostForm.Get("secret") == "secret"
		used[tok] = true
		action, host := "email", "cadenza.example.com"
		switch {
		case strings.HasPrefix(tok, "for-report"):
			action = "report"
		case tok == "other-host":
			host = "evil.example"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": ok, "action": action, "hostname": host})
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func verifier(srv *httptest.Server, siteKey, secret string) *turnstile.Verifier {
	return turnstile.New(turnstile.Config{SiteKey: siteKey, Secret: secret, Hostnames: []string{"cadenza.example.com", "api.example.com"}, URL: srv.URL, Client: srv.Client()})
}

// A token works once, for its action, on the web app's host, and the
// person's address goes with it.
func TestCheck(t *testing.T) {
	srv, seen := fakeCloudflare(t, http.StatusOK)
	v := verifier(srv, "site", "secret")
	ctx := context.Background()
	if v.SiteKey() != "site" {
		t.Fatalf("site key %q", v.SiteKey())
	}
	if err := v.Check(ctx, "good", "203.0.113.7", "email"); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0]["remoteip"] != "203.0.113.7" || (*seen)[0]["secret"] != "secret" {
		t.Fatalf("sent %v", (*seen)[0])
	}
	for _, c := range []struct{ token, action string }{
		{"good", "email"},       // used
		{"for-report", "email"}, // another action
		{"other-host", "email"}, // another host
		{"", "email"},           // none
	} {
		if err := v.Check(ctx, c.token, "203.0.113.7", c.action); !kernel.Is(err, kernel.KindForbidden) {
			t.Errorf("token %q for %s: %v", c.token, c.action, err)
		}
	}
	if err := v.Check(ctx, "for-report-2", "", "report"); err != nil {
		t.Fatalf("its own action: %v", err)
	}
}

// When Cloudflare can't answer, the request is refused with an error that
// says to try again.
func TestCheckFailsClosed(t *testing.T) {
	srv, _ := fakeCloudflare(t, http.StatusBadGateway)
	if err := verifier(srv, "site", "secret").Check(context.Background(), "good", "", "email"); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("Cloudflare down: %v", err)
	}
	srv.Close()
	if err := verifier(srv, "site", "secret").Check(context.Background(), "good", "", "email"); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("Cloudflare unreachable: %v", err)
	}
}

// Without both keys the check is off: no site key to show, nothing checked.
func TestOffWithoutBothKeys(t *testing.T) {
	srv, seen := fakeCloudflare(t, http.StatusOK)
	for _, v := range []*turnstile.Verifier{verifier(srv, "", "secret"), verifier(srv, "site", ""), nil} {
		if v.SiteKey() != "" {
			t.Fatal("a site key without both keys")
		}
	}
	if err := verifier(srv, "site", "").Check(context.Background(), "", "", "email"); err != nil || len(*seen) != 0 {
		t.Fatalf("checked while off: %v %d", err, len(*seen))
	}
}
