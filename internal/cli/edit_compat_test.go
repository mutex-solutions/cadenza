package cli

// A server from before joint editing can accept a request but only
// understands reading. It never echoes what kind of access was requested.

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

type beforeEditing struct{}

func (beforeEditing) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.URL.Path {
	case "GET " + openPath:
		writeFakeError(w, http.StatusForbidden, "forbidden", "not readable", "ask")
	case "POST " + openPath + "/request":
		fmt.Fprint(w, `{"status":"waiting","request_id":"ar_1"}`)
	case "GET /api/v1/version":
		fmt.Fprint(w, `{"version":"0.3.3"}`)
	default:
		return nil, fmt.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
	}
	return w.Result(), nil
}

func TestEditOnReadOnlyServer(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://cadenza.test")
	var out, stderr bytes.Buffer
	a := h.app(&out, &stderr)
	a.HTTP = &http.Client{Transport: beforeEditing{}}
	code := a.Run([]string{"open", openID, "--edit"})
	if code != spec.ExitNotAllowed || !strings.Contains(stderr.String()+out.String(), "0.3.4") {
		t.Fatalf("want exit 3 and the required server version, got %d: %s %s", code, &out, &stderr)
	}
}
