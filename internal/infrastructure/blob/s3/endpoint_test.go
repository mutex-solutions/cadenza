package s3

import (
	"net/http"
	"strings"
	"testing"
)

func TestUnreadableEndpointIsNotRepeated(t *testing.T) {
	cfg := testConfig("https://user:EXAMPLE%zz@files.invalid")
	cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { panic("unexpected request") })}
	store, err := New(cfg)
	if err == nil {
		_, err = store.EnsureBucket(t.Context())
	}
	if err == nil || strings.Contains(err.Error(), "EXAMPLE") {
		t.Error("expected an error without the address")
	}
}
