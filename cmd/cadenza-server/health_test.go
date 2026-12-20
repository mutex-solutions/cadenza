package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunHealth(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	port := srv.Listener.Addr().String()[strings.LastIndex(srv.Listener.Addr().String(), ":"):]

	for _, addr := range []string{port, "0.0.0.0" + port, "127.0.0.1" + port} {
		if err := runHealth(context.Background(), addr); err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
	}
	status = http.StatusServiceUnavailable
	if err := runHealth(context.Background(), port); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("a failing /healthz must fail: %v", err)
	}
	for _, addr := range []string{"", "nope"} {
		if err := runHealth(context.Background(), addr); err == nil {
			t.Fatalf("%q must fail", addr)
		}
	}
}
