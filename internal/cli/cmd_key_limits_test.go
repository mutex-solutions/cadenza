//go:build linux || darwin

package cli

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyLimitsSayWhatToDo(t *testing.T) {
	a, _, out, dir := newHelpApp(t)
	_ = a.cmdKey(t.Context(), []string{"run", "JOB", "--", "tool", strings.Repeat("x", 8193)})
	if !strings.Contains(out.String(), "8192 bytes") {
		t.Error(out.String())
	}
	out.Reset()
	a.keys.on = true
	a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"90"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	k := keyAgent{a: a, path: filepath.Join(dir, "job"), c: &client{a: a, server: "https://example.test"}}
	_, _ = k.reconcile(t.Context(), keyArgs{}, nil, false)
	if !strings.Contains(out.String(), "too_many") || !strings.Contains(out.String(), "1m30s") {
		t.Error(out.String())
	}
}
