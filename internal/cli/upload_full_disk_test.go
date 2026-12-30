package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An upload the server has no room for says so at once: asking again three
// times makes no room.
func TestAnUploadToAFullDiskSaysSo(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		http.Error(w, "The server's disk is full.", http.StatusInsufficientStorage)
	}))
	defer srv.Close()
	open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("a")), nil }
	err := (&client{a: &App{HTTP: http.DefaultClient}}).put(t.Context(), spec.Upload{URL: srv.URL}, open, 1)
	if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "disk is full") || asked != 1 {
		t.Fatalf("asked %d times: %v", asked, err)
	}
}

func TestUploadRetriesAcceptedButStopsAtFullDisk(t *testing.T) {
	a, _, _ := fakeApp(t)
	asked := 0
	a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		asked++
		status := http.StatusInsufficientStorage
		if asked == 1 {
			status = http.StatusAccepted
		}
		return &http.Response{StatusCode: status, Body: http.NoBody}, nil
	})}
	open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("a")), nil }
	err := (&client{a: a}).put(t.Context(), spec.Upload{URL: "https://example.test/file"}, open, 1)
	if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "disk is full") || asked != 2 {
		t.Fatalf("asked %d times: %v", asked, err)
	}
}
