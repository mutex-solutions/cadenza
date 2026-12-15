package publicpage

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A form posted from another site is refused before anything is read;
// the invite forms carry their token and post back to this server.
func TestInviteFormsAndOrigin(t *testing.T) {
	p := New(Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	req := httptest.NewRequest("POST", "https://cadenza.test/invites/stop", strings.NewReader("token=cz_in_x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://evil.test")
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("a cross-site post: %d", w.Code)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/invites/cz_in_abc", nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `value="cz_in_abc"`) || !strings.Contains(body, `action="/invites/claim"`) {
		t.Fatalf("invite form %d: %s", w.Code, body)
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "script-src") {
		t.Fatalf("policy %q", csp)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/invites/stop?token=cz_in_s", nil))
	if !strings.Contains(w.Body.String(), `value="cz_in_s"`) || w.Header().Get("X-Robots-Tag") == "" {
		t.Fatalf("stop form: %s", w.Body.String())
	}
}

func TestSameOrigin(t *testing.T) {
	for origin, ok := range map[string]bool{"": true, "https://cadenza.test": true, "https://evil.test": false, "%": false} {
		r := httptest.NewRequest("POST", "https://cadenza.test/invites/claim", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if sameOrigin(r) != ok {
			t.Errorf("%q: want %v", origin, ok)
		}
	}
}
