package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestHeaderLimit(t *testing.T) {
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = httpServer(t.Context(), ts.Listener.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	ts.Start()
	defer ts.Close()
	if got := ts.Config.MaxHeaderBytes; got != 64<<10 {
		t.Errorf("MaxHeaderBytes = %d, want 65536", got)
	}
	for _, tc := range []struct {
		name, path, cookie string
		want               int
	}{
		{"long cookies and URL", "/?q=" + strings.Repeat("a", 8<<10), strings.Repeat("item=placeholder; ", 512) + "end=yes", http.StatusNoContent},
		{"over the limit", "/metrics", "item=" + strings.Repeat("a", 80<<10), http.StatusRequestHeaderFieldsTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Cookie", tc.cookie)
			resp, err := ts.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}
